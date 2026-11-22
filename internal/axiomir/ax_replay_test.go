package axiomir

import (
	"encoding/json"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

func TestAXNumericRangeDistinguishesStrictSiblingAndParent(t *testing.T) {
	const intType = `{"kind":"int","lower":"0","upper":"10"}`
	const five = `{"op":"literal_int","type":` + intType + `,"value":"5"}`
	const ten = `{"op":"literal_int","type":` + intType + `,"value":"10"}`
	const child = `{"op":"int_add","result_type":` + intType + `,"values":[` + ten + `,` + five + `]}`
	const parent = `{"op":"int_add","result_type":` + intType + `,"values":[` + child + `,` + child + `]}`
	const conditional = `{"condition":{"op":"literal_bool","value":false},"else":` + five + `,"op":"if","result_type":` + intType + `,"then":` + child + `}`
	anchor := protocol.DomainDigest("test", []byte("expression"))
	for _, tc := range []struct {
		name, expression string
		path             []string
		instances        uint64
		fault, witness   bool
	}{
		{"strict sibling", parent, []string{"values", "1"}, 1, true, true},
		{"failed operands", parent, nil, 1, true, false},
		{"unselected branch", conditional, []string{"then"}, 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expression, err := strictjson.ParseCanonical([]byte(tc.expression), internalJSONLimits())
			if err != nil {
				t.Fatal(err)
			}
			trace := &axExpressionTrace{anchor: anchor, target: definition("prove", "numeric-range",
				ObligationSubject{Kind: "node-path", ID: anchor, Path: tc.path})}
			evaluator := concreteEvaluator{maxSteps: 100, replay: trace}
			_, err = evaluator.evaluate(expression, nil)
			if (err != nil) != tc.fault || trace.instances != tc.instances || (trace.witness != nil) != tc.witness {
				t.Fatalf("unexpected replay: instances=%d witness=%v err=%v", trace.instances, trace.witness, err)
			}
			if tc.witness {
				raw, err := json.Marshal(trace.witness)
				if err != nil {
					t.Fatal(err)
				}
				want := `{"kind":"numeric-range","location":{"anchor":"` + anchor.String() + `","context":[],"path":["values","1"]},"mathematical_value":{"kind":"int","value":"15"},"operands":[{"kind":"int","value":"10"},{"kind":"int","value":"5"}],"result_type":` + intType + `}`
				if string(raw) != want {
					t.Fatalf("witness = %s, want %s", raw, want)
				}
			}
		})
	}
}

func TestAXReplayGuardsAndBudget(t *testing.T) {
	doc, world := internalExecutionFixture(t, "ax-b01-correct")
	var target ObligationDefinition
	for _, candidate := range doc.StaticObligationDefinitions() {
		if candidate.Kind == "totality" {
			target = candidate
			break
		}
	}
	got, err := doc.ReplayAXTable(target, ConcreteWorld{}, internalExecutionLimits())
	if err != nil || got.Outcome != "input-rejected" || got.Detail != nil {
		t.Fatalf("incomplete input produced a target result: %+v, %v", got, err)
	}

	limits := internalExecutionLimits()
	limits.MaxSemanticSteps = 1
	got, err = doc.ReplayAXTable(target, world, limits)
	assertInternalCode(t, err, rejection.ResourceLimit)
	if got.Outcome != "" || got.Detail != nil {
		t.Fatalf("resource exhaustion produced a target result: %+v", got)
	}
}

// Legal map/filter nodes preserve keys. Exercise the defensive duplicate
// witness against an injected candidate, including its precedence over size.
func TestAXCandidateDuplicateKeyUsesFullTuple(t *testing.T) {
	tableID := protocol.DomainDigest("test", []byte("table"))
	recordID := protocol.DomainDigest("test", []byte("record"))
	nodeID := protocol.DomainDigest("test", []byte("node"))
	doc := Document{
		tables: map[protocol.Digest]tableDefinition{
			tableID: {capacity: "1", primaryKey: []string{"account", "line"}, recordType: recordID},
		},
		records: map[protocol.Digest]recordDefinition{
			recordID: {fields: map[string]fieldDefinition{
				"account": {typeInfo: valueType{kind: textValue}},
				"line":    {typeInfo: valueType{kind: intValue, lower: "0", upper: "99"}},
			}},
		},
	}
	row := func(line string) ConcreteRecord {
		return ConcreteRecord{RecordType: recordID, Fields: []ConcreteField{
			{Name: "account", Value: ConcreteValue{Kind: "text", Text: "a"}},
			{Name: "line", Value: ConcreteValue{Kind: "int", Integer: line}},
		}}
	}
	evaluator := concreteEvaluator{document: doc, maxSteps: 1_000}
	result := axReplayNode{candidate: ConcreteTable{Rows: []ConcreteRecord{row("10"), row("2"), row("10")}}}
	if err := evaluator.checkAXCandidate(nodeID, nodeDefinition{tableType: tableID}, &result); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(result.keyFault)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"key":[{"kind":"text","value":"a"},{"kind":"int","value":"10"}],"kind":"key-cardinality","node":"` + nodeID.String() + `","reason":"duplicate-key","rows":["1","2"]}`
	if string(raw) != want || result.cause["kind"] != "capacity" {
		t.Fatalf("key witness = %s, capacity cause = %v", raw, result.cause)
	}
}
