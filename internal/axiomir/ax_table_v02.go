package axiomir

import (
	"slices"
	"strconv"
	"strings"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

const SemanticsV02 = "a40ec7c4eecfde23a340fb61b67727b5393f01b7288d151a34168ec88a87dac7"
const unsupportedV02 rejection.Code = "unsupported-axiom-ir-v0.2"

var axTableKinds = []string{"int", "bool", "text", "enum", "input", "output", "filter", "map", "formula"}
var axTableOps = []string{"literal_bool", "literal_int", "literal_text", "literal_enum", "bound", "field", "not",
	"and", "eq", "le", "int_add", "int_sub", "if", "forall_rows", "lookup", "match_option"}

// Limit the reused independent parser/evaluator to the shared scalar
// input/filter/map subset of the two IR versions.
func visitAXTableV02(value strictjson.Value) error {
	items, array := value.Items()
	for _, item := range items {
		if err := visitAXTableV02(item); err != nil {
			return err
		}
	}
	if array {
		return nil
	}
	fields, _ := value.Members()
	for _, field := range fields {
		if field.Name == "kind" || field.Name == "op" {
			tag, err := text(field.Value)
			if err != nil {
				return err
			}
			allowed := axTableKinds
			if field.Name == "op" {
				allowed = axTableOps
			}
			if !slices.Contains(allowed, tag) {
				return rejection.New(unsupportedV02, "construct is outside the AX-B01 slice")
			}
		}
		if err := visitAXTableV02(field.Value); err != nil {
			return err
		}
	}
	return nil
}

type AXTableReplay struct {
	InputWF, Pre, Guaranteed, Forward, Backward bool
}

// ReplayAXTable evaluates WF and Pre before computing the addressed
// guarantee or key relation from a concrete, already source-bound world.
func (document Document) ReplayAXTable(target ObligationDefinition, world ConcreteWorld, limits ExecutionLimits) (AXTableReplay, error) {
	if limits.Ledger != nil {
		if limits.Owner == "" {
			limits.Owner = "axiom-ir-v0.2-replay"
		}
		defer limits.Ledger.ReleaseLogical(limits.Owner)
	}
	out := AXTableReplay{InputWF: document.CheckCompleteInputWorld(world).WellFormed}
	if !out.InputWF {
		return out, nil
	}
	pre, err := document.EvaluateAssumesWithLimits(world, limits)
	if err != nil {
		return out, err
	}
	out.Pre = pre.AllTrue
	if !out.Pre {
		return out, nil
	}
	execution, err := document.executeValidated(world, limits)
	if err != nil {
		return out, err
	}
	switch target.Kind {
	case "contract-guarantee":
		out.Guaranteed, err = document.EvaluateGuaranteeWithLimits(target.Subject.ID, world, execution.Outputs, limits)
	case "row-coverage":
		out.Forward, out.Backward, err = document.replayCoverage(target.Subject.ID, execution, limits)
	default:
		err = rejection.New(unsupportedV02, "target is outside the AX-B01 replay slice")
	}
	return out, err
}

func (document Document) replayCoverage(id protocol.Digest, execution ProgramExecution, limits ExecutionLimits) (bool, bool, error) {
	node := document.nodes[id]
	if node.kind != "filter" && node.kind != "map" {
		return false, false, rejection.New(unsupportedV02, "coverage node is outside the AX-B01 slice")
	}
	from := document.nodes[node.predecessors[0]]
	source := execution.nodes[node.predecessors[0]]
	target := execution.nodes[id]
	outputKey := document.tables[node.tableType].primaryKey
	sourceKey := document.tables[from.tableType].primaryKey
	evaluator := concreteEvaluator{document: document, maxSteps: limits.MaxSemanticSteps, ledger: limits.Ledger}
	var predicate strictjson.Value
	if node.kind == "filter" {
		predicate, _ = member(node.definition, "predicate")
	} else {
		sourceKey = make([]string, len(outputKey))
		for i, field := range outputKey {
			projection, _ := projectionByName(node.expressions, field)
			sourceKey[i], _, _ = directBoundField(projection.value, 0)
		}
	}
	expected := make(map[string]int, len(source.Rows))
	actual := make(map[string]int, len(target.Rows))
	for _, row := range source.Rows {
		if node.kind == "filter" {
			value, err := evaluator.evaluate(predicate, []evaluationValue{{kind: recordValue, record: &row}})
			if err != nil {
				return false, false, err
			}
			if !value.truth {
				continue
			}
		}
		key := keyIdentity(row, sourceKey)
		expected[key]++
	}
	for _, row := range target.Rows {
		key := keyIdentity(row, outputKey)
		actual[key]++
	}
	forward, backward := true, true
	for key := range expected {
		forward = forward && expected[key] == 1 && actual[key] == 1
	}
	for key := range actual {
		backward = backward && actual[key] == 1 && expected[key] == 1
	}
	return forward, backward, nil
}

// Key fields are already type-checked with the same domains on both sides.
// Each scalar is framed by its byte length, including empty Text values.
func keyIdentity(row ConcreteRecord, fields []string) string {
	var key strings.Builder
	for _, name := range fields {
		for _, field := range row.Fields {
			if field.Name != name {
				continue
			}
			value := field.Value
			var scalar string
			switch value.Kind {
			case "bool":
				scalar = strconv.FormatBool(value.Bool)
			case "int":
				scalar = value.Integer
			case "text":
				scalar = value.Text
			case "enum":
				scalar = value.EnumMember
			}
			key.WriteString(strconv.Itoa(len(scalar)))
			key.WriteByte(':')
			key.WriteString(scalar)
			break
		}
	}
	return key.String()
}
