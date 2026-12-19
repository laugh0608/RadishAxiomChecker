package axiomir

import (
	"cmp"
	"slices"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

type AXCoreLimits struct {
	Steps, Edges, Paths, Descriptors uint64
}

type axCoreAnchor struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type axCoreStep struct {
	Anchor   axCoreAnchor `json:"anchor"`
	Path     []string     `json:"path"`
	Premises []string     `json:"premises"`
	Rule     string       `json:"rule"`
}

type axCoreMeter struct {
	left   AXCoreLimits
	ledger *resourcebudget.Ledger
	err    error
}

func (m *axCoreMeter) charge(edges uint64, path []string) bool {
	if m.err != nil {
		return false
	}
	// Rule paths use only the fixed ASCII grammar and decimal indices.
	size := uint64(2)
	for i, part := range path {
		if i != 0 {
			size++
		}
		size += uint64(len(part)) + 2
	}
	if m.left.Steps == 0 || edges > m.left.Edges || size > m.left.Paths {
		m.err = rejection.New(rejection.ConcreteCheckMismatch, "completed core derivation exceeds its production budget")
		return false
	}
	m.left.Steps--
	m.left.Edges -= edges
	m.left.Paths -= size
	m.err = m.ledger.ChargeSemanticSteps(1 + edges + size)
	return m.err == nil
}

func (m *axCoreMeter) descriptors(n uint64) bool {
	if m.err != nil {
		return false
	}
	if n > m.left.Descriptors {
		m.err = rejection.New(rejection.ConcreteCheckMismatch, "completed field-origin derivation exceeds its descriptor budget")
		return false
	}
	m.left.Descriptors -= n
	m.err = m.ledger.ChargeSemanticSteps(n)
	return m.err == nil
}

func coreText(v strictjson.Value, field string) string {
	child, _ := member(v, field)
	result, _ := child.Text()
	return result
}

func coreChild(v strictjson.Value, field string) strictjson.Value {
	result, _ := member(v, field)
	return result
}

type axExprChild struct {
	value strictjson.Value
	path  []string
}

// This rule table follows the positional premises of the shared scalar IR.
func axExprChildren(v strictjson.Value, op string, path []string) []axExprChild {
	var fields []string
	switch op {
	case "field":
		fields = []string{"record"}
	case "not":
		fields = []string{"value"}
	case "and", "int_add":
		fields = []string{"values"}
	case "eq", "le", "int_sub":
		fields = []string{"left", "right"}
	case "if":
		fields = []string{"condition", "then", "else"}
	case "match_option":
		fields = []string{"subject", "none", "some"}
	case "forall_rows":
		fields = []string{"table", "body"}
	case "lookup":
		fields = []string{"table", "keys"}
	}
	var children []axExprChild
	for _, name := range fields {
		x := coreChild(v, name)
		sub := appendPath(path, name)
		if items, ok := x.Items(); ok {
			for i, item := range items {
				children = append(children, axExprChild{item, appendPath(sub, strconv.Itoa(i))})
			}
		} else {
			children = append(children, axExprChild{x, sub})
		}
	}
	return children
}

func (d Document) axCoreNodeOrder() ([]protocol.Digest, error) {
	order, err := d.executionOrder()
	if err != nil {
		return nil, err
	}
	depth := make(map[protocol.Digest]int, len(order))
	for _, id := range order {
		for _, p := range d.nodes[id].predecessors {
			depth[id] = max(depth[id], depth[p]+1)
		}
	}
	slices.SortFunc(order, func(a, b protocol.Digest) int {
		if n := cmp.Compare(depth[a], depth[b]); n != 0 {
			return n
		}
		return cmp.Compare(a.String(), b.String())
	})
	return order, nil
}

func (d Document) RebuildAXEmptyEffects(limits AXCoreLimits, ledger *resourcebudget.Ledger) (map[string]any, error) {
	meter := axCoreMeter{left: limits, ledger: ledger}
	steps := make([]axCoreStep, 0)
	push := func(anchor axCoreAnchor, path []string, rule string, premises ...string) string {
		if !meter.charge(uint64(len(premises)), path) {
			return ""
		}
		index := strconv.Itoa(len(steps))
		steps = append(steps, axCoreStep{anchor, append([]string{}, path...), append([]string{}, premises...), rule})
		return index
	}
	nodeSteps, inputSteps, outputSteps := map[protocol.Digest]string{}, map[string]string{}, map[string]string{}
	var visit func(strictjson.Value, axCoreAnchor, []string) string
	visit = func(v strictjson.Value, a axCoreAnchor, path []string) string {
		if meter.err != nil {
			return ""
		}
		op := coreText(v, "op")
		if op == "" {
			kind, name := coreText(v, "kind"), coreText(v, "name")
			// Table interface references use the same names as the checked IR.
			if kind == "input" && inputSteps[name] != "" {
				return push(a, path, "interface.input", inputSteps[name])
			}
			if kind == "output" && outputSteps[name] != "" {
				return push(a, path, "interface.output", outputSteps[name])
			}
			meter.err = rejection.New(unsupportedV02, "unsupported effect interface")
			return ""
		}
		var premises []string
		for _, child := range axExprChildren(v, op, path) {
			premises = append(premises, visit(child.value, a, child.path))
		}
		return push(a, path, "expr."+op, premises...)
	}
	order, err := d.axCoreNodeOrder()
	if err != nil {
		return nil, err
	}
	for _, id := range order {
		node, anchor := d.nodes[id], axCoreAnchor{id.String(), "node"}
		var premises []string
		for _, prev := range node.predecessors {
			premises = append(premises, nodeSteps[prev])
		}
		switch node.kind {
		case "filter":
			premises = append(premises, visit(coreChild(node.definition, "predicate"), anchor, []string{"predicate"}))
		case "map":
			for i, field := range node.expressions {
				premises = append(premises, visit(field.value, anchor, []string{"fields", strconv.Itoa(i), "expression"}))
			}
		}
		step := push(anchor, nil, "node."+node.kind, premises...)
		nodeSteps[id] = step
		if node.kind == "input" {
			inputSteps[node.port] = step
		}
	}
	for _, name := range d.outputInterfaces {
		outputSteps[name] = push(axCoreAnchor{name, "output"}, nil, "output.bind", nodeSteps[d.outputNodes[name]])
	}
	contracts := make([]string, 0, len(d.contracts))
	for _, id := range coreSortedIDs(d.contracts) {
		c, a := d.contracts[id], axCoreAnchor{id.String(), "contract"}
		premise := visit(coreChild(c.definition, "expression"), a, []string{"expression"})
		contracts = append(contracts, push(a, nil, "contract."+c.role, premise))
	}
	a := axCoreAnchor{d.DomainDigest.String(), "document"}
	premises := []string{push(a, []string{"effects"}, "effects.empty")}
	for _, id := range d.nodeOrder {
		premises = append(premises, nodeSteps[id])
	}
	for _, name := range d.outputInterfaces {
		premises = append(premises, outputSteps[name])
	}
	root := push(a, nil, "program.empty", append(premises, contracts...)...)
	if meter.err != nil {
		return nil, meter.err
	}
	return map[string]any{"root": root, "steps": steps}, nil
}
