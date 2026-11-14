package bundle

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

type axModelName struct{ name, sort string }
type axFreeSymbol struct {
	axModelName
	port, slot, component, literal string
}
type axModelSlot struct{ port, slot, component string }

// The compact profile sorts legacy free term names lexicographically before
// numbering them. Reconstruct only the scalar input prefix of that term
// sequence. Transformations and the asserted formula do not allocate free
// terms and are outside this check.
func axExpectedFree(inputs []axiomir.AXModelInput, literals []string, budget *axModelBudget) ([]axFreeSymbol, error) {
	if uint64(len(literals)) > axModelMaxItems {
		return nil, axModelLimit("model Text literals")
	}
	if err := budget.chargeCells(uint64(len(literals))); err != nil {
		return nil, err
	}
	free := make([]axFreeSymbol, 0)
	next := uint64(2) // the legacy DAG reserves false and true
	for _, literal := range literals {
		free = append(free, axFreeSymbol{axModelName: axModelName{strconv.FormatUint(next, 10), "Text"}, literal: literal})
		next++
	}
	// Each pair of distinct literals contributes equality and negation.
	next += uint64(len(literals)) * uint64(len(literals)-1)
	var slots uint64
	maxSlots := min(budget.limits.InputSlots, budget.limits.Query.Base.Slots)
	for _, input := range inputs {
		capacity, err := strconv.ParseUint(input.Capacity, 10, 64)
		if err != nil || capacity > maxSlots-slots || capacity > (axModelMaxItems-uint64(len(free)))/uint64(len(input.Fields)+1) {
			return nil, axModelLimit("model input slots")
		}
		slots += capacity
		width := uint64(len(input.Fields) + 1)
		if err := budget.chargeCells(capacity * width); err != nil {
			return nil, err
		}
		var bounded uint64
		for _, field := range input.Fields {
			if field.Sort == "Int" {
				bounded++
			}
		}
		// Each bounded scalar contributes two endpoints, two comparisons,
		// a conjunction, and the two applications of its WF implication.
		// Row ranges combine only when there is more than one, then the
		// activity guard contributes two applications.
		span := width + 7*bounded + 2
		if bounded > 1 {
			span++
		}
		for i := uint64(0); i < capacity; i++ {
			slot := strconv.FormatUint(i, 10)
			free = append(free, axFreeSymbol{axModelName: axModelName{strconv.FormatUint(next, 10), "Bool"},
				port: input.Name, slot: slot, component: "active"})
			for j, f := range input.Fields {
				free = append(free, axFreeSymbol{axModelName: axModelName{strconv.FormatUint(next+uint64(j)+1, 10), f.Sort},
					port: input.Name, slot: slot, component: strconv.Itoa(j)})
			}
			next += span
		}
		// Each scalar key equality uses the leaf guard, then key equality
		// is negated and implied by joint activity.
		pairTerms := 3*uint64(len(input.Key)) + 4
		if len(input.Key) > 1 {
			pairTerms++
		}
		if capacity > 1 {
			next += capacity * (capacity - 1) / 2 * pairTerms
		}
	}
	if err := budget.sortWork(len(free)); err != nil {
		return nil, err
	}
	slices.SortFunc(free, func(a, b axFreeSymbol) int { return cmp.Compare(a.name, b.name) })
	width := len(strconv.Itoa(max(0, len(free)-1)))
	for i := range free {
		free[i].name = fmt.Sprintf("s%0*d", width, i)
	}
	return free, nil
}

const axModelMaxItems uint64 = 32768

func axModelParseJSON(raw []byte, budget *axModelBudget) error {
	limits := requestEnvelopeLimits
	limits.MaxItems = axModelMaxItems
	limits.Counter = budget.ledger
	_, err := strictjson.ParseCanonical(raw, limits)
	return err
}

func axVerifyModelSymbols(raw, query []byte, queryPin string, free []axFreeSymbol, budget *axModelBudget) (map[string]string, error) {
	if err := axModelParseJSON(raw, budget); err != nil {
		return nil, err
	}
	sorts, derived, err := axQueryNames(query, free, budget)
	if err != nil {
		return nil, err
	}
	symbols := make([]any, 0, len(free))
	for _, symbol := range free {
		origin := map[string]string{"kind": "text-literal", "value": symbol.literal}
		if symbol.component != "" {
			origin = map[string]string{"kind": "input", "interface": symbol.port, "slot": symbol.slot, "component": symbol.component}
		}
		symbols = append(symbols, map[string]any{"name": symbol.name, "sort": symbol.sort, "origin": origin})
	}
	err = budget.compareJSON(raw, map[string]any{"format": "axiom-p4-query-symbols", "version": "0.1",
		"query_raw_digest": queryPin, "symbols": symbols, "derived": derived}, budget.limits.SymbolBytes,
		"symbol origins or declaration inventory differ")
	if err != nil {
		return nil, err
	}
	return sorts, nil
}

func axVerifyModelLayout(raw []byte, request solverRequestV02, inputs []axiomir.AXModelInput, budget *axModelBudget) error {
	if err := axModelParseJSON(raw, budget); err != nil {
		return err
	}
	var items uint64
	for _, port := range inputs {
		items += 2 + uint64(len(port.Fields)) + uint64(len(port.Key))
	}
	if items > budget.limits.LayoutItems {
		return axModelLimit("bound model layout items")
	}
	if err := budget.chargeCells(items); err != nil {
		return err
	}
	ports := slices.Clone(inputs)
	slices.SortFunc(ports, func(a, b axiomir.AXModelInput) int { return cmp.Compare(a.Name, b.Name) })
	layouts := make([]any, 0, len(ports))
	for _, port := range ports {
		components := make([]any, 0, len(port.Fields))
		for i, field := range port.Fields {
			components = append(components, map[string]any{"index": strconv.Itoa(i), "path": []string{field.Name},
				"role": "value", "sort": field.Sort, "value_type": field.Type})
		}
		layouts = append(layouts, map[string]any{"interface": port.Name, "node": port.Node.String(),
			"record_type": port.Record.String(), "table_type": port.Table.String(),
			"capacity": port.Capacity, "primary_key": port.Key, "components": components})
	}
	return budget.compareJSON(raw, map[string]any{"format": "axiom-p4-input-layout", "version": "0.1",
		"query_raw_digest": request.Query.RawDigest, "ir_artifact": request.Binding.IR, "inputs": layouts},
		budget.limits.LayoutBytes, "input layout differs from IR")
}

// Query names come from the exact request-bound bytes. Check the compact
// declaration grammar and command boundaries without interpreting the formula.
func axQueryNames(query []byte, free []axFreeSymbol, budget *axModelBudget) (map[string]string, []map[string]string, error) {
	bad := axBadModel("compact query declaration inventory differs")
	lines := bytes.SplitSeq(query, []byte("\n"))
	lineNumber, freeIndex := 0, 0
	sorts := make(map[string]string)
	derived := make([]map[string]string, 0)
	asserted, done, ended := false, false, false
	var freeItems uint64 = 5
	for _, symbol := range free {
		if symbol.component == "" {
			freeItems += 6
		} else {
			freeItems += 8
		}
	}
	if freeItems > axModelMaxItems {
		return nil, nil, axModelLimit("compact query free-symbol inventory")
	}
	for line := range lines {
		lineNumber++
		if err := budget.ledger.ChargeSemanticSteps(1 + uint64(len(line))/16); err != nil {
			return nil, nil, err
		}
		text := string(line)
		switch {
		case ended:
			return nil, nil, bad
		case done:
			if text != "" {
				return nil, nil, bad
			}
			ended = true
		case lineNumber == 1:
			if text != "(set-logic QF_UFLIA)" {
				return nil, nil, bad
			}
		case lineNumber == 2:
			if text != "(declare-sort Text 0)" {
				return nil, nil, bad
			}
		case freeIndex < len(free):
			if text != "(declare-const "+free[freeIndex].name+" "+free[freeIndex].sort+")" {
				return nil, nil, bad
			}
			sorts[free[freeIndex].name] = free[freeIndex].sort
			freeIndex++
		case asserted:
			if text != "(check-sat)" {
				return nil, nil, bad
			}
			done = true
		case strings.HasPrefix(text, "(assert "):
			if !axOneQueryForm(line) {
				return nil, nil, bad
			}
			asserted = true
		default:
			prefix := "(define-fun d" + strconv.Itoa(len(derived)) + " () "
			tail, ok := strings.CutPrefix(text, prefix)
			sort, body, separated := strings.Cut(tail, " ")
			if !ok || !separated || len(body) < 2 || !axSort(sort) || !axOneQueryForm(line) {
				return nil, nil, bad
			}
			// Each declaration adds one array element with two members.
			// The existing input-symbol entries and envelope take space too.
			if freeItems+3*uint64(len(derived)+1) > axModelMaxItems {
				return nil, nil, axModelLimit("compact query declaration inventory")
			}
			derived = append(derived, map[string]string{"name": "d" + strconv.Itoa(len(derived)), "sort": sort})
		}
	}
	if !ended {
		return nil, nil, bad
	}
	for _, item := range derived {
		sorts[item["name"]] = item["sort"]
	}
	if err := budget.ledger.ChargeSemanticSteps(uint64(len(derived))); err != nil {
		return nil, nil, err
	}
	slices.SortFunc(derived, func(a, b map[string]string) int { return cmp.Compare(a["name"], b["name"]) })
	return sorts, derived, nil
}

func axOneQueryForm(line []byte) bool {
	depth := 0
	for i, b := range line {
		switch b {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && i != len(line)-1 {
				return false
			}
			if depth < 0 {
				return false
			}
		default:
			if b < ' ' || b > '~' || strings.ContainsRune(";|\"", rune(b)) {
				return false
			}
		}
	}
	return len(line) > 0 && line[0] == '(' && depth == 0
}

func axSort(s string) bool { return s == "Bool" || s == "Int" || s == "Text" }

func axBadModel(detail string) error   { return rejection.New(rejection.ConcreteCheckMismatch, detail) }
func axModelLimit(detail string) error { return rejection.New(rejection.ResourceLimit, detail) }
