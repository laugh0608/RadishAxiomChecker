package bundle

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"math/bits"
	"slices"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

type axModelLimits struct {
	AliasEdges     uint64 `json:"alias_edges,string"`
	CandidateBytes uint64 `json:"candidate_bytes,string"`
	DecodeSteps    uint64 `json:"decode_steps,string"`
	Definitions    uint64 `json:"definitions,string"`
	InputSlots     uint64 `json:"input_slots,string"`
	IntegerDigits  uint64 `json:"integer_digits,string"`
	LayoutBytes    uint64 `json:"layout_bytes,string"`
	LayoutItems    uint64 `json:"layout_items,string"`
	Query          axModelQueryLimits
	RequestBytes   uint64 `json:"request_bytes,string"`
	ResponseBytes  uint64 `json:"response_bytes,string"`
	SymbolBytes    uint64 `json:"symbol_bytes,string"`
	SyntaxDepth    uint64 `json:"syntax_depth,string"`
	SyntaxNodes    uint64 `json:"syntax_nodes,string"`
	TextBytes      uint64 `json:"text_bytes,string"`
	TokenBytes     uint64 `json:"token_bytes,string"`
	Tokens         uint64 `json:"tokens,string"`
	ValueCells     uint64 `json:"value_cells,string"`
	WorldBytes     uint64 `json:"world_bytes,string"`
}

type axModelQueryLimits struct {
	Base struct {
		IRJSON struct {
			Bytes uint64 `json:"max_input_bytes,string"`
			Depth uint64 `json:"max_nesting,string"`
			Items uint64 `json:"max_values,string"`
		} `json:"ir_json"`
		Slots       uint64 `json:"max_input_slots,string"`
		Cells       uint64 `json:"max_value_cells,string"`
		Expressions uint64 `json:"max_expression_instances,string"`
		Comparisons uint64 `json:"max_slot_comparisons,string"`
		Nodes       uint64 `json:"max_smt_nodes,string"`
		Output      uint64 `json:"max_output_bytes,string"`
	}
	Compact struct {
		Depth  uint64 `json:"max_dag_depth,string"`
		Digits uint64 `json:"max_integer_digits,string"`
		Edges  uint64 `json:"max_normalized_edges,string"`
		Nodes  uint64 `json:"max_normalized_nodes,string"`
		Cells  uint64 `json:"max_scratch_cells,string"`
		Bytes  uint64 `json:"max_temporary_bytes,string"`
		Steps  uint64 `json:"max_work_steps,string"`
	}
}

type axModelBudget struct {
	limits             axModelLimits
	ledger             *resourcebudget.Ledger
	steps, text, cells uint64
}

func (m *axModelBudget) work(n uint64) error {
	if n > m.limits.DecodeSteps-m.steps {
		return axModelLimit("model decode steps")
	}
	m.steps += n
	return m.ledger.ChargeSemanticSteps(n)
}
func (m *axModelBudget) chargeText(n uint64) error {
	if n > m.limits.TextBytes-m.text {
		return axModelLimit("model Text bytes")
	}
	m.text += n
	return m.work(n)
}
func (m *axModelBudget) chargeCells(n uint64) error {
	if n > m.limits.ValueCells-m.cells {
		return axModelLimit("model value cells")
	}
	m.cells += n
	return m.work(n)
}

func (m *axModelBudget) sortWork(n int) error {
	// Prepay a bounded comparison/movement envelope for sorting.
	return m.work(uint64(n) * uint64(4*bits.Len(uint(n))+1))
}

type axModelCandidate struct {
	Format, Version, Request, Response string
	World                              json.RawMessage
	TextClasses                        json.RawMessage `json:"text_classes"`
}

func (in V02Inspection) checkAXModels(doc axiomir.Document, inv evidenceInventory, batch batchV02, ledger *resourcebudget.Ledger) []V02SemanticCheck {
	var checks []V02SemanticCheck
	for _, entry := range batch.Executions {
		if ledger.Checkpoint() != nil {
			break
		}
		run := inv.executions[entry.Execution]
		if run.Mode != replayMode || run.Result.Kind != "completed" {
			continue
		}
		parent := inv.executions[entry.Upstream.Execution]
		solve, ok := in.axCompletedSolve(inv, parent)
		if !ok || solve.capture.Terminal.Status != "sat" {
			continue
		}
		symbols, layout := solve.request.Symbols, solve.request.Layout
		world, candidate := input(run, "world"), input(run, "model-world-candidate")
		err := in.verifyAXModel(doc, inv, parent, run, solve, ledger)
		check := axTargetCheck("concrete-check-replay", "passed", "verification-checked", run.Obligation,
			output(parent, "response"), symbols, layout, world, candidate)
		if err != nil {
			code, _ := rejection.CodeOf(err)
			if code == rejection.ResourceLimit {
				check = axTargetCheck("state-support", "incomplete", "source-unavailable", run.Obligation,
					output(parent, "response"), symbols, layout)
			} else {
				check.Outcome, check.Code = "rejected", "concrete-check-mismatch"
			}
		}
		checks = append(checks, check)
	}
	return checks
}

func (in V02Inspection) verifyAXModel(doc axiomir.Document, inv evidenceInventory, solveRun, replay executionV02,
	solve axSolve, ledger *resourcebudget.Ledger) error {
	candidateRaw, err := in.artifact(inv, input(replay, "model-world-candidate"), "axiom-p4-model-world-candidate", "0.1")
	if err != nil {
		return err
	}
	worldRaw, err := in.artifact(inv, input(replay, "world"), "axiom-p4-world", "0.1")
	if err != nil {
		return err
	}
	owner := "v0.2-ax-model"
	defer ledger.ReleaseLogical(owner)
	rebuilt, err := in.rebuildAXModel(doc, inv, solveRun, solve, ledger, owner, uint64(len(candidateRaw)+len(worldRaw)))
	if err != nil {
		return err
	}
	if uint64(len(candidateRaw)) > rebuilt.budget.limits.CandidateBytes || uint64(len(worldRaw)) > rebuilt.budget.limits.WorldBytes {
		return axModelLimit("bound model artifact bytes")
	}
	if err := axModelParseJSON(candidateRaw, &rebuilt.budget); err != nil {
		return err
	}
	var candidate axModelCandidate
	if err := decodeStructure(candidateRaw, &candidate); err != nil {
		return err
	}
	if candidate.Format != "axiom-p4-model-world-candidate" || candidate.Version != "0.1" ||
		candidate.Request != input(solveRun, "request") || candidate.Response != output(solveRun, "response") ||
		!bytes.Equal(worldRaw, candidate.World) {
		return axBadModel("model candidate or world binding differs")
	}

	if err := rebuilt.budget.compareJSON(worldRaw, rebuilt.world, rebuilt.budget.limits.WorldBytes, "rebuilt model world differs"); err != nil {
		return err
	}
	if err := rebuilt.budget.compareJSON(candidate.TextClasses, rebuilt.classes, rebuilt.budget.limits.CandidateBytes, "rebuilt model Text classes differ"); err != nil {
		return err
	}
	return ledger.Checkpoint()
}

type axRebuiltModel struct {
	world, classes []any
	budget         axModelBudget
}

// rebuildAXModel reconstructs the world before applying the production cap on
// encoded world bytes. Interrupted model attempts have no candidate artifact.
func (in V02Inspection) rebuildAXModel(doc axiomir.Document, inv evidenceInventory, solveRun executionV02, solve axSolve,
	ledger *resourcebudget.Ledger, owner string, extraBytes uint64) (axRebuiltModel, error) {
	r := solve.request
	var limits struct {
		Component    axModelLimits
		ProcessOuter json.RawMessage `json:"process_outer"`
		ToolInternal json.RawMessage `json:"tool_internal"`
	}
	if err := decodeStructure(r.Limits, &limits); err != nil || !axCanonicalLimits(r.Limits) {
		return axRebuiltModel{}, axBadModel("invalid bound model limits")
	}
	var outer struct {
		Stdin  uint64 `json:"stdin_bytes,string"`
		Stdout uint64 `json:"stdout_bytes,string"`
		Stderr uint64 `json:"stderr_bytes,string"`
		Wall   uint64 `json:"wall_clock_ms,string"`
		Memory uint64 `json:"working_memory_bytes,string"`
	}
	if err := decodeStructure(limits.ProcessOuter, &outer); err != nil {
		return axRebuiltModel{}, axBadModel("invalid bound process limits")
	}
	if outer.Stdin != 1048576 || outer.Stdout != solveStdoutLimit || outer.Stderr != solveStderrLimit ||
		outer.Wall != 6000 || outer.Memory != 134217728 ||
		string(limits.ToolInternal) != `{"semantic_steps":"1000000","wall_clock_ms":"5000"}` {
		return axRebuiltModel{}, axBadModel("wrong production process limits")
	}
	budget := axModelBudget{limits: limits.Component, ledger: ledger}
	symbols, err := in.artifact(inv, r.Symbols, "axiom-p4-query-symbols", "0.1")
	if err != nil {
		return axRebuiltModel{}, err
	}
	layout, err := in.artifact(inv, r.Layout, "axiom-p4-input-layout", "0.1")
	if err != nil {
		return axRebuiltModel{}, err
	}
	query, err := in.artifact(inv, r.Query.RawDigest, "axiom-smtlib2-qf-uflia-query0.3", "0.3")
	if err != nil {
		return axRebuiltModel{}, err
	}
	if uint64(len(symbols)) > budget.limits.SymbolBytes || uint64(len(layout)) > budget.limits.LayoutBytes ||
		uint64(len(query)) > min(outer.Stdin, budget.limits.Query.Base.Output) || uint64(len(solve.stdout)) > outer.Stdout ||
		inv.artifacts[solve.capture.Stderr.pin()].ByteLength > outer.Stderr ||
		inv.artifacts[input(solveRun, "request")].ByteLength > budget.limits.RequestBytes ||
		inv.artifacts[output(solveRun, "response")].ByteLength > budget.limits.ResponseBytes {
		return axRebuiltModel{}, axModelLimit("bound model artifact bytes")
	}
	scratch := 16*(uint64(len(symbols)+len(layout)+len(solve.stdout))+extraBytes) + uint64(len(query))
	if err := ledger.AcquireLogical(owner, scratch); err != nil {
		return axRebuiltModel{}, err
	}
	inputs := doc.AXModelInputs()
	if err := axVerifyModelLayout(layout, r, inputs, &budget); err != nil {
		return axRebuiltModel{}, err
	}
	literals := doc.AXModelTextLiterals()
	free, err := axExpectedFree(inputs, literals, &budget)
	if err != nil {
		return axRebuiltModel{}, err
	}
	sorts, err := axVerifyModelSymbols(symbols, query, r.Query.RawDigest, free, &budget)
	if err != nil {
		return axRebuiltModel{}, err
	}
	model, err := axParseSAT(solve.stdout, sorts, free, &budget)
	if err != nil {
		return axRebuiltModel{}, err
	}
	world, classes, err := axBuildModelWorld(doc, inputs, free, model, literals, &budget)
	if err != nil {
		return axRebuiltModel{}, err
	}
	return axRebuiltModel{world, classes, budget}, nil
}

func axCanonicalLimits(raw []byte) bool {
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil {
		return false
	}
	for _, item := range object {
		if len(item) != 0 && item[0] == '{' {
			if !axCanonicalLimits(item) {
				return false
			}
		} else {
			var value string
			if json.Unmarshal(item, &value) != nil || !canonicalUint(value) {
				return false
			}
		}
	}
	return true
}

// Use the same collection, depth and step ledger for the generated JSON
// projection as for the external artifacts it is compared against.
func (m *axModelBudget) compareJSON(want []byte, value any, maxBytes uint64, mismatch string) error {
	limits := requestEnvelopeLimits
	limits.MaxItems = axModelMaxItems
	limits.Counter = m.ledger
	encoded, err := encodeV02WithLimits(value, limits)
	if err != nil {
		return err
	}
	if uint64(len(encoded)) > maxBytes {
		return axModelLimit("rebuilt model artifact bytes")
	}
	if err := m.ledger.ChargeSemanticSteps(1 + uint64(len(encoded))/16); err != nil {
		return err
	}
	if err := m.ledger.Checkpoint(); err != nil {
		return err
	}
	if !bytes.Equal(want, encoded) {
		return axBadModel(mismatch)
	}
	return nil
}

type axTextClass struct {
	text     string
	anchored bool
	used     []string
}

func axBuildModelWorld(doc axiomir.Document, inputs []axiomir.AXModelInput, free []axFreeSymbol, model map[string]string,
	literals []string, budget *axModelBudget) ([]any, []any, error) {
	lookup := make(map[axModelSlot]string)
	textClasses := make(map[string]*axTextClass)
	orderedClasses := make([]*axTextClass, 0)
	known := make(map[string]bool, len(literals))
	for _, literal := range literals {
		known[literal] = true
	}
	for _, symbol := range free {
		if err := budget.chargeCells(1); err != nil {
			return nil, nil, err
		}
		if symbol.component != "" {
			lookup[axModelSlot{symbol.port, symbol.slot, symbol.component}] = symbol.name
		}
		if symbol.sort != "Text" {
			continue
		}
		atom := model[symbol.name]
		class := textClasses[atom]
		if class == nil {
			class = &axTextClass{}
			textClasses[atom] = class
			orderedClasses = append(orderedClasses, class)
		}
		if symbol.component == "" {
			if class.anchored && class.text != symbol.literal {
				return nil, nil, axBadModel("distinct Text literals share an atom")
			}
			class.text, class.anchored = symbol.literal, true
		}
	}
	number := 0
	for _, class := range orderedClasses {
		if class.anchored {
			continue
		}
		for suffix := 0; ; suffix++ {
			text := fmt.Sprintf("@axiom-text:%d:%d", number, suffix)
			if err := budget.chargeText(uint64(len(text))); err != nil {
				return nil, nil, err
			}
			if !known[text] {
				class.text = text
				break
			}
		}
		number++
	}

	ports := slices.Clone(inputs)
	slices.SortFunc(ports, func(a, b axiomir.AXModelInput) int { return cmp.Compare(a.Name, b.Name) })
	world := make([]any, 0, len(ports))
	for _, port := range ports {
		capacity, _ := strconv.Atoi(port.Capacity) // bounded when reconstructing the free-symbol inventory
		table := axiomir.ConcreteTable{Name: port.Name}
		for slot := range capacity {
			index := strconv.Itoa(slot)
			if err := budget.work(1); err != nil {
				return nil, nil, err
			}
			if model[lookup[axModelSlot{port.Name, index, "active"}]] == "false" {
				continue
			}
			if err := budget.chargeCells(1 + uint64(len(port.Fields))); err != nil {
				return nil, nil, err
			}
			row := axiomir.ConcreteRecord{RecordType: port.Record, Fields: make([]axiomir.ConcreteField, 0, len(port.Fields))}
			for i, field := range port.Fields {
				name := lookup[axModelSlot{port.Name, index, strconv.Itoa(i)}]
				value := model[name]
				if field.Sort == "Text" {
					class := textClasses[value]
					class.used = append(class.used, name)
					value = class.text
					if err := budget.chargeText(uint64(len(value))); err != nil {
						return nil, nil, err
					}
				}
				concrete, err := doc.AXModelScalar(field, value)
				if err != nil {
					return nil, nil, err
				}
				row.Fields = append(row.Fields, axiomir.ConcreteField{Name: field.Name, Value: concrete})
			}
			table.Rows = append(table.Rows, row)
		}
		if err := budget.sortWork(len(table.Rows) * max(1, len(port.Key))); err != nil {
			return nil, nil, err
		}
		if err := doc.AXOrderModelRows(&table); err != nil {
			return nil, nil, err
		}
		rows := make([]any, 0, len(table.Rows))
		for _, row := range table.Rows {
			fields := make([]any, 0, len(row.Fields))
			for _, field := range row.Fields {
				fields = append(fields, map[string]any{"name": field.Name, "value": axModelScalarJSON(field.Value)})
			}
			rows = append(rows, map[string]any{"kind": "record", "record_type": port.Record.String(), "fields": fields})
		}
		world = append(world, map[string]any{"interface": port.Name, "table_type": port.Table.String(), "rows": rows})
	}
	classes := make([]any, 0)
	for _, class := range orderedClasses {
		if class.anchored || len(class.used) == 0 {
			continue
		}
		if err := budget.sortWork(len(class.used)); err != nil {
			return nil, nil, err
		}
		slices.Sort(class.used)
		classes = append(classes, map[string]any{"symbols": class.used, "text": class.text})
	}
	return world, classes, nil
}

func axModelScalarJSON(value axiomir.ConcreteValue) any {
	switch value.Kind {
	case "bool":
		return map[string]any{"kind": "bool", "value": value.Bool}
	case "int":
		return map[string]any{"kind": "int", "value": value.Integer}
	case "enum":
		return map[string]any{"kind": "enum", "enum_type": value.EnumType.String(), "member": value.EnumMember}
	default:
		return map[string]any{"kind": "text", "value": value.Text}
	}
}
