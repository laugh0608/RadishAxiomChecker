package axiomir

import (
	"encoding/json"
	"math/big"
	"slices"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

// Field order matches the member order in the replay's canonical JSON.
type axRowContext struct {
	Key  []map[string]any `json:"key"`
	Node string           `json:"node"`
}

type axLocation struct {
	Anchor  string         `json:"anchor"`
	Context []axRowContext `json:"context"`
	Path    []string       `json:"path"`
}

type axRangeFault struct{ location axLocation }

func (fault *axRangeFault) Error() string {
	return "concrete integer result is outside its declared range"
}

type axExpressionTrace struct {
	target    ObligationDefinition
	anchor    protocol.Digest
	path      []string
	context   []axRowContext
	instances uint64
	witness   map[string]any
}

func (trace *axExpressionTrace) matchesTarget() bool {
	return trace.target.Kind == "numeric-range" && trace.target.Subject.ID == trace.anchor &&
		slices.Equal(trace.target.Subject.Path, trace.path)
}

func (trace *axExpressionTrace) location() axLocation {
	return axLocation{Anchor: trace.anchor.String(), Path: append([]string{}, trace.path...), Context: append([]axRowContext{}, trace.context...)}
}

func (evaluator *concreteEvaluator) observeAXArithmetic() {
	if evaluator.replay != nil && evaluator.replay.matchesTarget() {
		evaluator.replay.instances++
	}
}

func (evaluator *concreteEvaluator) checkedArithmetic(integer *big.Int, resultType strictjson.Value, left, right *big.Int) (evaluationValue, error) {
	value, err := evaluator.checkedInteger(integer, resultType)
	if _, failed := err.(*ExecutionFailure); !failed || evaluator.replay == nil {
		return value, err
	}
	trace := evaluator.replay
	location := trace.location()
	if trace.witness == nil && trace.matchesTarget() {
		rawType, err := strictjson.CanonicalBytes(resultType)
		if err != nil {
			return evaluationValue{}, err
		}
		trace.witness = map[string]any{
			"kind": "numeric-range", "location": location,
			"operands":           []map[string]string{axInt(left), axInt(right)},
			"mathematical_value": axInt(integer), "result_type": json.RawMessage(rawType),
		}
	}
	return evaluationValue{}, &axRangeFault{location}
}

func axInt(value *big.Int) map[string]string {
	return map[string]string{"kind": "int", "value": value.String()}
}

func (evaluator *concreteEvaluator) isAXRangeFault(err error) bool {
	_, ok := err.(*axRangeFault)
	return ok
}

func (evaluator *concreteEvaluator) evaluateChild(value strictjson.Value, env []evaluationValue, path ...string) (evaluationValue, error) {
	trace := evaluator.replay
	if trace == nil {
		return evaluator.evaluate(value, env)
	}
	original := len(trace.path)
	trace.path = append(trace.path, path...)
	result, err := evaluator.evaluate(value, env)
	trace.path = trace.path[:original]
	return result, err
}

func (evaluator *concreteEvaluator) evaluatePair(left, right strictjson.Value, env []evaluationValue, leftPath, rightPath []string) (evaluationValue, evaluationValue, error) {
	first, firstErr := evaluator.evaluateChild(left, env, leftPath...)
	if firstErr != nil && !evaluator.isAXRangeFault(firstErr) {
		return evaluationValue{}, evaluationValue{}, firstErr
	}
	second, secondErr := evaluator.evaluateChild(right, env, rightPath...)
	if secondErr != nil && !evaluator.isAXRangeFault(secondErr) {
		return evaluationValue{}, evaluationValue{}, secondErr
	}
	if firstErr != nil {
		return evaluationValue{}, evaluationValue{}, firstErr
	}
	return first, second, secondErr
}

func (evaluator *concreteEvaluator) evaluateForallBody(body, ref strictjson.Value, table *ConcreteTable, row *ConcreteRecord, env []evaluationValue) (evaluationValue, error) {
	if evaluator.replay == nil {
		return evaluator.evaluate(body, env)
	}
	// resolveTable already validated the reference and concrete interface.
	direction, _ := member(ref, "kind")
	kind, _ := direction.Text()
	var id protocol.Digest
	if kind == "output" {
		id = evaluator.document.outputNodes[table.Name]
	} else {
		for candidate, node := range evaluator.document.nodes {
			if node.kind == "input" && node.port == table.Name {
				id = candidate
				break
			}
		}
	}
	return evaluator.evaluateAXRow(body, env, id, *row, "body")
}

func (evaluator *concreteEvaluator) evaluateAXRow(value strictjson.Value, env []evaluationValue, source protocol.Digest, row ConcreteRecord, path ...string) (evaluationValue, error) {
	node, ok := evaluator.document.nodes[source]
	if !ok {
		return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "replay row context cannot resolve its source")
	}
	key, err := evaluator.axReplayKey(row, evaluator.document.tables[node.tableType].primaryKey)
	if err != nil {
		return evaluationValue{}, err
	}
	trace := evaluator.replay
	trace.context = append(trace.context, axRowContext{Key: key, Node: source.String()})
	result, err := evaluator.evaluateChild(value, env, path...)
	trace.context = trace.context[:len(trace.context)-1]
	return result, err
}

func (evaluator *concreteEvaluator) axReplayKey(row ConcreteRecord, fields []string) ([]map[string]any, error) {
	key := make([]map[string]any, 0, len(fields))
	for _, field := range fields {
		if err := evaluator.step(); err != nil {
			return nil, err
		}
		value, ok := concreteRecordField(row, field)
		if !ok {
			return nil, rejection.New(rejection.ConcreteCheckMismatch, "replay key field is unavailable")
		}
		item := map[string]any{"kind": value.Kind}
		switch value.Kind {
		case "bool":
			item["value"] = value.Bool
		case "int":
			item["value"] = value.Integer
		case "text":
			item["value"] = value.Text
		case "enum":
			item["enum_type"], item["member"] = value.EnumType.String(), value.EnumMember
		}
		key = append(key, item)
	}
	return key, nil
}

func (evaluator *concreteEvaluator) evaluateNodeRow(value strictjson.Value, env []evaluationValue, source protocol.Digest, path ...string) (evaluationValue, error) {
	if evaluator.replay == nil {
		return evaluator.evaluate(value, env)
	}
	return evaluator.evaluateAXRow(value, env, source, *env[0].record, path...)
}
