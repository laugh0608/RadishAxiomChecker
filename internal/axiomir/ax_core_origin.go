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

type axOriginEdge struct {
	Role string `json:"role"`
	Step int    `json:"step,string"`
}

type axOriginOutputStep struct {
	Anchor   axCoreAnchor      `json:"anchor"`
	Gap      bool              `json:"gap"`
	Item     string            `json:"item"`
	Labels   map[string]string `json:"labels"`
	Path     []string          `json:"path"`
	Premises []axOriginEdge    `json:"premises"`
	Rule     string            `json:"rule"`
}

type axOriginNode struct {
	fields                      map[string]int
	control, evaluation, record int
}

var axPublicLabels = map[string]string{"declared": "public", "inferred": "public", "propagated": "public", "type_summary": "public"}

// RebuildAXFieldOrigin supports the scalar, publicly declared input/filter/map
// fragment. In this fragment every declared and propagated label is public.
// P1 supplies checked scopes and types; sensitive declarations and additional
// value-shape rules remain outside this sufficient condition.
func (d Document) RebuildAXFieldOrigin(subject ObligationSubject, limits AXCoreLimits, meterLedger *resourcebudget.Ledger) (map[string]any, error) {
	m := axCoreMeter{left: limits, ledger: meterLedger}
	unsupported := rejection.New(unsupportedV02, "field-origin is outside the public scalar fragment")
	var steps []axOriginOutputStep
	push := func(a axCoreAnchor, path []string, rule, item string, edges ...axOriginEdge) int {
		if !m.charge(uint64(len(edges)), path) {
			return 0
		}
		index := len(steps)
		steps = append(steps, axOriginOutputStep{Anchor: a, Item: item, Labels: axPublicLabels, Path: append([]string{}, path...),
			Premises: append([]axOriginEdge{}, edges...), Rule: rule})
		return index
	}
	recordStep := map[protocol.Digest]int{}
	fieldStep := map[protocol.Digest]map[string]int{}
	fieldOrder := map[protocol.Digest][]string{}
	recordIDs := coreSortedIDs(d.records)
	tableIDs := coreSortedIDs(d.tables)
	m.descriptors(6*uint64(len(recordIDs)) + 2*uint64(len(tableIDs)) + 5*uint64(len(d.nodes)))
	for _, id := range recordIDs {
		a := axCoreAnchor{id.String(), "record-type"}
		fields := d.records[id].fields
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		slices.Sort(names)
		fieldOrder[id] = names
		fieldStep[id] = map[string]int{}
		var edges []axOriginEdge
		for i, name := range names {
			if fields[name].label != publicLabel {
				return nil, unsupported
			}
			m.descriptors(1)
			step := push(a, []string{"fields", strconv.Itoa(i)}, "decl.field", name)
			fieldStep[id][name] = step
			edges = append(edges, axOriginEdge{"declaration", step})
		}
		recordStep[id] = push(a, nil, "decl.record", "", edges...)
	}
	tableStep := map[protocol.Digest]int{}
	for _, id := range tableIDs {
		tableStep[id] = push(axCoreAnchor{id.String(), "table-type"}, nil, "decl.table", "",
			axOriginEdge{"declaration", recordStep[d.tables[id].recordType]})
	}
	order, err := d.axCoreNodeOrder()
	if err != nil {
		return nil, err
	}
	nodes := map[protocol.Digest]axOriginNode{}
	for _, id := range order {
		if m.err != nil {
			return nil, m.err
		}
		node, a := d.nodes[id], axCoreAnchor{id.String(), "node"}
		record := d.tables[node.tableType].recordType
		names, declarations := fieldOrder[record], fieldStep[record]
		current := axOriginNode{fields: map[string]int{}}
		tableDecl := axOriginEdge{"declaration", tableStep[node.tableType]}
		m.descriptors(2 + uint64(len(names)))
		if node.kind == "input" {
			for _, name := range names {
				current.fields[name] = push(a, []string{"port"}, "input.field", name, axOriginEdge{"declaration", declarations[name]}, tableDecl)
			}
			current.control = push(a, nil, "input.control", "")
			current.evaluation = push(a, nil, "input.evaluation", "", tableDecl)
		} else {
			m.descriptors(1)
			previousID := node.predecessors[0]
			source := nodes[previousID]
			sourceRecord := d.tables[d.nodes[previousID].tableType].recordType
			var visit func(strictjson.Value, []string) int
			visit = func(v strictjson.Value, path []string) int {
				if !m.descriptors(1) {
					return 0
				}
				op := coreText(v, "op")
				var edges []axOriginEdge
				switch op {
				case "literal_bool", "literal_int", "literal_enum", "literal_text":
				case "bound":
					if coreText(v, "index") != "0" {
						m.err = unsupported
						return 0
					}
					edges = []axOriginEdge{{"value", source.record}, {"evaluation", source.record}}
				case "field":
					record := coreChild(v, "record")
					if coreText(record, "op") != "bound" {
						m.err = unsupported
						return 0
					}
					parent := visit(record, appendPath(path, "record"))
					name := coreText(v, "field")
					edges = []axOriginEdge{{"value", source.fields[name]}, {"evaluation", parent}, {"declaration", fieldStep[sourceRecord][name]}}
				case "not", "and", "eq", "le", "int_add", "int_sub":
					for _, child := range axExprChildren(v, op, path) {
						step := visit(child.value, child.path)
						edges = append(edges, axOriginEdge{"value", step}, axOriginEdge{"evaluation", step})
					}
				default:
					m.err = unsupported
					return 0
				}
				return push(a, path, "expr."+op, "", edges...)
			}
			eval := []axOriginEdge{{"evaluation", source.evaluation}}
			if node.kind == "filter" {
				predicate := visit(coreChild(node.definition, "predicate"), []string{"predicate"})
				current.control = push(a, nil, "filter.control", "", axOriginEdge{"selection", source.control}, axOriginEdge{"selection", predicate})
				for _, name := range names {
					current.fields[name] = push(a, nil, "filter.field", name, axOriginEdge{"value", source.fields[name]}, axOriginEdge{"declaration", declarations[name]})
				}
				eval = append(eval, axOriginEdge{"evaluation", predicate})
			} else {
				current.control = push(a, nil, "map.control", "", axOriginEdge{"selection", source.control})
				for i, field := range node.expressions {
					path := []string{"fields", strconv.Itoa(i)}
					expr := visit(field.value, appendPath(path, "expression"))
					step := push(a, path, "field.assign", field.fieldName, axOriginEdge{"value", expr},
						axOriginEdge{"declaration", declarations[field.fieldName]})
					current.fields[field.fieldName] = step
					eval = append(eval, axOriginEdge{"evaluation", step})
				}
			}
			current.evaluation = push(a, nil, node.kind+".evaluation", "", eval...)
		}
		var edges []axOriginEdge
		for _, name := range names {
			edges = append(edges, axOriginEdge{"value", current.fields[name]})
		}
		current.record = push(a, nil, "node.record", "", append(edges, axOriginEdge{"evaluation", current.evaluation}, tableDecl)...)
		nodes[id] = current
	}
	id := d.outputNodes[subject.Interface]
	node, ok := nodes[id]
	field, present := node.fields[subject.Name]
	if !ok || !present {
		return nil, unsupported
	}
	record := d.tables[d.nodes[id].tableType].recordType
	value := push(axCoreAnchor{subject.Interface, "output"}, nil, "output.field", subject.Name,
		axOriginEdge{"value", field}, axOriginEdge{"declaration", fieldStep[record][subject.Name]})
	if !m.descriptors(3 * uint64(len(steps))) {
		return nil, m.err
	}
	roots := []int{node.control, node.evaluation, value}
	kept := make([]bool, len(steps))
	for _, i := range roots {
		kept[i] = true
	}
	for i := len(steps) - 1; i >= 0; i-- {
		if kept[i] {
			for _, edge := range steps[i].Premises {
				kept[edge.Step] = true
			}
		}
	}
	indices := make([]int, len(steps))
	closure := make([]axOriginOutputStep, 0)
	for i, step := range steps {
		if !kept[i] {
			continue
		}
		indices[i] = len(closure)
		for j, edge := range step.Premises {
			step.Premises[j].Step = indices[edge.Step]
		}
		closure = append(closure, step)
	}
	return map[string]any{"steps": closure, "gaps": []string{},
		"roots":  map[string]string{"control": strconv.Itoa(indices[roots[0]]), "evaluation": strconv.Itoa(indices[roots[1]]), "value": strconv.Itoa(indices[roots[2]])},
		"target": map[string]string{"interface": subject.Interface, "name": subject.Name, "node": id.String(), "record_type": record.String()}}, nil
}

func coreSortedIDs[V any](entries map[protocol.Digest]V) []protocol.Digest {
	ids := make([]protocol.Digest, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b protocol.Digest) int { return cmp.Compare(a.String(), b.String()) })
	return ids
}
