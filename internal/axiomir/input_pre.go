package axiomir

import (
	"math/big"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

// AssumeEvaluation records which retained assume contracts evaluated false.
// It is a dynamic result for one concrete input, not a proof.
type AssumeEvaluation struct {
	AllTrue bool
	Failed  []protocol.Digest
}

type evaluationValue struct {
	kind       valueKind
	truth      bool
	integer    *big.Int
	text       string
	enumType   protocol.Digest
	enumMember string
	record     *ConcreteRecord
	some       bool
}

type concreteEvaluator struct {
	document Document
	input    ConcreteWorld
	output   ConcreteWorld
	steps    uint64
	maxSteps uint64
	ledger   *resourcebudget.Ledger
	replay   *axExpressionTrace
}

// EvaluateAssumes evaluates the locked input-only assume subset independently
// from production execution. The current subset covers scalar literals,
// De Bruijn bound records, fields, Bool connectives, exact equality, Int <=,
// if, forall_rows, primary-key lookup, and match_option.
func (document Document) EvaluateAssumes(world ConcreteWorld, maxSteps uint64) (AssumeEvaluation, error) {
	return document.EvaluateAssumesWithLimits(world, ExecutionLimits{MaxSemanticSteps: maxSteps})
}

func (document Document) EvaluateAssumesWithLimits(
	world ConcreteWorld,
	limits ExecutionLimits,
) (AssumeEvaluation, error) {
	evaluator := concreteEvaluator{
		document: document, input: world,
		maxSteps: limits.MaxSemanticSteps, ledger: limits.Ledger,
	}
	result := AssumeEvaluation{AllTrue: true}
	for _, id := range document.assumeContracts {
		contract, exists := document.contracts[id]
		if !exists || contract.kind != "formula" || contract.role != "assume" {
			return AssumeEvaluation{}, rejection.New(rejection.ConcreteCheckMismatch, "retained assume contract is unavailable")
		}
		fields, err := object(contract.definition, "expression", "kind", "role")
		if err != nil {
			return AssumeEvaluation{}, err
		}
		value, err := evaluator.evaluate(fields["expression"], nil)
		if err != nil {
			return AssumeEvaluation{}, err
		}
		if value.kind != boolValue {
			return AssumeEvaluation{}, rejection.New(rejection.ConcreteCheckMismatch, "assume evaluation did not produce Bool")
		}
		if !value.truth {
			result.AllTrue = false
			result.Failed = append(result.Failed, id)
		}
	}
	return result, nil
}

func (evaluator *concreteEvaluator) evaluate(
	value strictjson.Value,
	environment []evaluationValue,
) (evaluationValue, error) {
	if err := evaluator.step(); err != nil {
		return evaluationValue{}, err
	}
	opValue, err := member(value, "op")
	if err != nil {
		return evaluationValue{}, err
	}
	op, err := text(opValue)
	if err != nil {
		return evaluationValue{}, err
	}
	switch op {
	case "literal_bool":
		fields, err := object(value, "op", "value")
		if err != nil {
			return evaluationValue{}, err
		}
		truth, err := boolean(fields["value"])
		return evaluationValue{kind: boolValue, truth: truth}, err
	case "literal_int":
		fields, err := object(value, "op", "type", "value")
		if err != nil {
			return evaluationValue{}, err
		}
		integer, err := canonicalInteger(fields["value"], false)
		if err != nil {
			return evaluationValue{}, err
		}
		return evaluator.checkedInteger(integer, fields["type"])
	case "literal_text":
		fields, err := object(value, "op", "value")
		if err != nil {
			return evaluationValue{}, err
		}
		spelling, err := text(fields["value"])
		return evaluationValue{kind: textValue, text: spelling}, err
	case "literal_enum":
		fields, err := object(value, "enum_type", "member", "op")
		if err != nil {
			return evaluationValue{}, err
		}
		enumType, err := digest(fields["enum_type"])
		if err != nil {
			return evaluationValue{}, err
		}
		member, err := text(fields["member"])
		return evaluationValue{kind: enumValue, enumType: enumType, enumMember: member}, err
	case "bound":
		fields, err := object(value, "index", "op")
		if err != nil {
			return evaluationValue{}, err
		}
		index, err := canonicalInteger(fields["index"], true)
		if err != nil {
			return evaluationValue{}, err
		}
		if !index.IsUint64() || index.Uint64() >= uint64(len(environment)) {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "bound index is outside the concrete evaluation environment")
		}
		return environment[index.Uint64()], nil
	case "field":
		fields, err := object(value, "field", "op", "record")
		if err != nil {
			return evaluationValue{}, err
		}
		record, err := evaluator.evaluateChild(fields["record"], environment, "record")
		if err != nil {
			return evaluationValue{}, err
		}
		if record.kind != recordValue || record.record == nil {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "field evaluation requires a concrete record")
		}
		fieldName, err := name(fields["field"])
		if err != nil {
			return evaluationValue{}, err
		}
		field, exists := concreteRecordField(*record.record, fieldName)
		if !exists {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "field evaluation cannot resolve the concrete field")
		}
		return concreteScalar(field)
	case "not":
		fields, err := object(value, "op", "value")
		if err != nil {
			return evaluationValue{}, err
		}
		operand, err := evaluator.evaluateChild(fields["value"], environment, "value")
		if err != nil || operand.kind != boolValue {
			return evaluationValue{}, concreteBoolError(err, "not evaluation requires Bool")
		}
		return evaluationValue{kind: boolValue, truth: !operand.truth}, nil
	case "and":
		fields, err := object(value, "op", "values")
		if err != nil {
			return evaluationValue{}, err
		}
		values, err := array(fields["values"])
		if err != nil {
			return evaluationValue{}, err
		}
		truth := true
		var fault error
		for index, child := range values {
			operand, err := evaluator.evaluateChild(child, environment, "values", strconv.Itoa(index))
			if evaluator.isAXRangeFault(err) {
				if fault == nil {
					fault = err
				}
				continue
			}
			if err != nil || operand.kind != boolValue {
				return evaluationValue{}, concreteBoolError(err, "and evaluation requires Bool operands")
			}
			truth = truth && operand.truth
		}
		return evaluationValue{kind: boolValue, truth: truth}, fault
	case "eq":
		fields, err := object(value, "left", "op", "right")
		if err != nil {
			return evaluationValue{}, err
		}
		left, right, err := evaluator.evaluatePair(fields["left"], fields["right"], environment, []string{"left"}, []string{"right"})
		if err != nil {
			return evaluationValue{}, err
		}
		equal, err := equalEvaluationValues(left, right)
		return evaluationValue{kind: boolValue, truth: equal}, err
	case "le":
		fields, err := object(value, "left", "op", "right")
		if err != nil {
			return evaluationValue{}, err
		}
		left, right, err := evaluator.evaluatePair(fields["left"], fields["right"], environment, []string{"left"}, []string{"right"})
		if err != nil {
			return evaluationValue{}, err
		}
		if left.kind != intValue || right.kind != intValue || left.integer == nil || right.integer == nil {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "le evaluation requires concrete Int operands")
		}
		return evaluationValue{kind: boolValue, truth: left.integer.Cmp(right.integer) <= 0}, nil
	case "int_add":
		fields, err := object(value, "op", "result_type", "values")
		if err != nil {
			return evaluationValue{}, err
		}
		values, err := array(fields["values"])
		if err != nil || len(values) != 2 {
			return evaluationValue{}, concreteIntError(err, "int_add evaluation requires exactly two Int operands")
		}
		evaluator.observeAXArithmetic()
		left, right, err := evaluator.evaluatePair(values[0], values[1], environment, []string{"values", "0"}, []string{"values", "1"})
		if err != nil {
			return evaluationValue{}, err
		}
		if left.kind != intValue || right.kind != intValue || left.integer == nil || right.integer == nil {
			return evaluationValue{}, concreteIntError(nil, "int_add evaluation requires Int operands")
		}
		return evaluator.checkedArithmetic(new(big.Int).Add(left.integer, right.integer), fields["result_type"], left.integer, right.integer)
	case "int_sub":
		evaluator.observeAXArithmetic()
		fields, err := object(value, "left", "op", "result_type", "right")
		if err != nil {
			return evaluationValue{}, err
		}
		left, right, err := evaluator.evaluatePair(fields["left"], fields["right"], environment, []string{"left"}, []string{"right"})
		if err != nil {
			return evaluationValue{}, err
		}
		if left.kind != intValue || right.kind != intValue || left.integer == nil || right.integer == nil {
			return evaluationValue{}, concreteIntError(nil, "int_sub evaluation requires Int operands")
		}
		return evaluator.checkedArithmetic(new(big.Int).Sub(left.integer, right.integer), fields["result_type"], left.integer, right.integer)
	case "if":
		fields, err := object(value, "condition", "else", "op", "result_type", "then")
		if err != nil {
			return evaluationValue{}, err
		}
		condition, err := evaluator.evaluateChild(fields["condition"], environment, "condition")
		if err != nil || condition.kind != boolValue {
			return evaluationValue{}, concreteBoolError(err, "if evaluation requires a Bool condition")
		}
		if condition.truth {
			return evaluator.evaluateChild(fields["then"], environment, "then")
		}
		return evaluator.evaluateChild(fields["else"], environment, "else")
	case "forall_rows":
		fields, err := object(value, "body", "op", "table")
		if err != nil {
			return evaluationValue{}, err
		}
		table, _, err := evaluator.resolveTable(fields["table"])
		if err != nil {
			return evaluationValue{}, err
		}
		truth := true
		var fault error
		for rowIndex := range table.Rows {
			if err := evaluator.step(); err != nil {
				return evaluationValue{}, err
			}
			bodyEnvironment := prependEvaluation(
				evaluationValue{kind: recordValue, record: &table.Rows[rowIndex]}, environment,
			)
			body, err := evaluator.evaluateForallBody(fields["body"], fields["table"], table, &table.Rows[rowIndex], bodyEnvironment)
			if evaluator.isAXRangeFault(err) {
				if fault == nil {
					fault = err
				}
				continue
			}
			if err != nil || body.kind != boolValue {
				return evaluationValue{}, concreteBoolError(err, "forall_rows body evaluation requires Bool")
			}
			truth = truth && body.truth
			if !truth && evaluator.replay == nil {
				break
			}
		}
		return evaluationValue{kind: boolValue, truth: truth}, fault
	case "lookup":
		fields, err := object(value, "keys", "op", "table")
		if err != nil {
			return evaluationValue{}, err
		}
		table, definition, err := evaluator.resolveTable(fields["table"])
		if err != nil {
			return evaluationValue{}, err
		}
		keyExpressions, err := array(fields["keys"])
		if err != nil {
			return evaluationValue{}, err
		}
		if len(keyExpressions) != len(definition.primaryKey) {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "lookup key arity differs from the concrete table primary key")
		}
		keys := make([]evaluationValue, len(keyExpressions))
		var fault error
		for index, expression := range keyExpressions {
			keys[index], err = evaluator.evaluateChild(expression, environment, "keys", strconv.Itoa(index))
			if evaluator.isAXRangeFault(err) {
				if fault == nil {
					fault = err
				}
				continue
			}
			if err != nil {
				return evaluationValue{}, err
			}
		}
		if fault != nil {
			return evaluationValue{}, fault
		}
		var match *ConcreteRecord
		for rowIndex := range table.Rows {
			if err := evaluator.step(); err != nil {
				return evaluationValue{}, err
			}
			matches := true
			for keyIndex, fieldName := range definition.primaryKey {
				field, exists := concreteRecordField(table.Rows[rowIndex], fieldName)
				if !exists {
					return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "lookup row omits a primary-key field")
				}
				actual, err := concreteScalar(field)
				if err != nil {
					return evaluationValue{}, err
				}
				equal, err := equalEvaluationValues(keys[keyIndex], actual)
				if err != nil {
					return evaluationValue{}, err
				}
				matches = matches && equal
			}
			if matches {
				if match != nil {
					return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "lookup found multiple rows for one primary key")
				}
				match = &table.Rows[rowIndex]
			}
		}
		return evaluationValue{kind: optionRecordValue, record: match, some: match != nil}, nil
	case "match_option":
		fields, err := object(value, "none", "op", "result_type", "some", "subject")
		if err != nil {
			return evaluationValue{}, err
		}
		subject, err := evaluator.evaluateChild(fields["subject"], environment, "subject")
		if err != nil {
			return evaluationValue{}, err
		}
		if subject.kind != optionRecordValue {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "match_option evaluation requires an optional record")
		}
		if !subject.some {
			return evaluator.evaluateChild(fields["none"], environment, "none")
		}
		return evaluator.evaluateChild(fields["some"], prependEvaluation(
			evaluationValue{kind: recordValue, record: subject.record}, environment,
		), "some")
	case "count_where":
		fields, err := object(value, "op", "predicate", "result_type", "table")
		if err != nil {
			return evaluationValue{}, err
		}
		table, _, err := evaluator.resolveTable(fields["table"])
		if err != nil {
			return evaluationValue{}, err
		}
		count := new(big.Int)
		for rowIndex := range table.Rows {
			if err := evaluator.step(); err != nil {
				return evaluationValue{}, err
			}
			predicate, err := evaluator.evaluate(fields["predicate"], prependEvaluation(
				evaluationValue{kind: recordValue, record: &table.Rows[rowIndex]}, environment,
			))
			if err != nil || predicate.kind != boolValue {
				return evaluationValue{}, concreteBoolError(err, "count_where predicate evaluation requires Bool")
			}
			if predicate.truth {
				count.Add(count, big.NewInt(1))
			}
		}
		return evaluator.checkedInteger(count, fields["result_type"])
	case "sum_where":
		fields, err := object(value, "op", "predicate", "result_type", "table", "value")
		if err != nil {
			return evaluationValue{}, err
		}
		table, _, err := evaluator.resolveTable(fields["table"])
		if err != nil {
			return evaluationValue{}, err
		}
		sum := new(big.Int)
		for rowIndex := range table.Rows {
			if err := evaluator.step(); err != nil {
				return evaluationValue{}, err
			}
			rowEnvironment := prependEvaluation(
				evaluationValue{kind: recordValue, record: &table.Rows[rowIndex]}, environment,
			)
			predicate, err := evaluator.evaluate(fields["predicate"], rowEnvironment)
			if err != nil || predicate.kind != boolValue {
				return evaluationValue{}, concreteBoolError(err, "sum_where predicate evaluation requires Bool")
			}
			if !predicate.truth {
				continue
			}
			term, err := evaluator.evaluate(fields["value"], rowEnvironment)
			if err != nil {
				return evaluationValue{}, err
			}
			if term.kind != intValue || term.integer == nil {
				return evaluationValue{}, concreteIntError(nil, "sum_where value evaluation requires Int")
			}
			sum.Add(sum, term.integer)
		}
		return evaluator.checkedInteger(sum, fields["result_type"])
	default:
		return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "expression op is outside the locked concrete evaluator")
	}
}

func (evaluator *concreteEvaluator) resolveTable(value strictjson.Value) (*ConcreteTable, tableDefinition, error) {
	fields, err := object(value, "kind", "name")
	if err != nil {
		return nil, tableDefinition{}, err
	}
	kind, err := text(fields["kind"])
	if err != nil {
		return nil, tableDefinition{}, err
	}
	interfaceName, err := name(fields["name"])
	if err != nil {
		return nil, tableDefinition{}, err
	}
	interfaces := evaluator.document.inputTables
	world := &evaluator.input
	if kind == "output" {
		interfaces = evaluator.document.outputTables
		world = &evaluator.output
	} else if kind != "input" {
		return nil, tableDefinition{}, rejection.New(rejection.ConcreteCheckMismatch, "concrete table reference has an unknown direction")
	}
	tableID, exists := interfaces[interfaceName]
	if !exists {
		return nil, tableDefinition{}, rejection.New(rejection.ConcreteCheckMismatch, "concrete table interface is unavailable")
	}
	definition, exists := evaluator.document.tables[tableID]
	if !exists {
		return nil, tableDefinition{}, rejection.New(rejection.ConcreteCheckMismatch, "concrete table definition is unavailable")
	}
	for index := range world.Tables {
		if world.Tables[index].Name == interfaceName {
			return &world.Tables[index], definition, nil
		}
	}
	return nil, tableDefinition{}, rejection.New(rejection.ConcreteCheckMismatch, "concrete world omits a referenced table")
}

func (evaluator *concreteEvaluator) step() error {
	return evaluator.chargeSteps(1)
}

func (evaluator *concreteEvaluator) chargeSteps(amount uint64) error {
	if amount > evaluator.maxSteps-evaluator.steps {
		return rejection.New(rejection.ResourceLimit, "concrete evaluation exceeds its semantic step limit")
	}
	evaluator.steps += amount
	return evaluator.ledger.ChargeSemanticSteps(amount)
}

func (evaluator *concreteEvaluator) checkedInteger(
	integer *big.Int,
	typeValue strictjson.Value,
) (evaluationValue, error) {
	fields, err := object(typeValue, "kind", "lower", "upper")
	if err != nil {
		return evaluationValue{}, err
	}
	if err := requireText(fields["kind"], "int", rejection.ConcreteCheckMismatch, "runtime integer result type must be Int"); err != nil {
		return evaluationValue{}, err
	}
	lower, err := canonicalInteger(fields["lower"], false)
	if err != nil {
		return evaluationValue{}, err
	}
	upper, err := canonicalInteger(fields["upper"], false)
	if err != nil {
		return evaluationValue{}, err
	}
	if integer.Cmp(lower) < 0 || integer.Cmp(upper) > 0 {
		return evaluationValue{}, &ExecutionFailure{Kind: "numeric-range", Detail: "concrete integer result is outside its declared range"}
	}
	return evaluationValue{kind: intValue, integer: new(big.Int).Set(integer)}, nil
}

func concreteRecordField(record ConcreteRecord, name string) (ConcreteValue, bool) {
	for _, field := range record.Fields {
		if field.Name == name {
			return field.Value, true
		}
	}
	return ConcreteValue{}, false
}

func concreteScalar(value ConcreteValue) (evaluationValue, error) {
	switch value.Kind {
	case "bool":
		return evaluationValue{kind: boolValue, truth: value.Bool}, nil
	case "int":
		integer, ok := parseConcreteInteger(value.Integer)
		if !ok {
			return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "concrete Int is not canonical")
		}
		return evaluationValue{kind: intValue, integer: integer}, nil
	case "text":
		return evaluationValue{kind: textValue, text: value.Text}, nil
	case "enum":
		return evaluationValue{kind: enumValue, enumType: value.EnumType, enumMember: value.EnumMember}, nil
	default:
		return evaluationValue{}, rejection.New(rejection.ConcreteCheckMismatch, "concrete field is not a supported scalar value")
	}
}

func equalEvaluationValues(left, right evaluationValue) (bool, error) {
	if left.kind != right.kind {
		return false, rejection.New(rejection.ConcreteCheckMismatch, "concrete equality operands have different kinds")
	}
	switch left.kind {
	case boolValue:
		return left.truth == right.truth, nil
	case intValue:
		if left.integer == nil || right.integer == nil {
			return false, rejection.New(rejection.ConcreteCheckMismatch, "concrete Int equality has an unavailable operand")
		}
		return left.integer.Cmp(right.integer) == 0, nil
	case textValue:
		return left.text == right.text, nil
	case enumValue:
		return left.enumType == right.enumType && left.enumMember == right.enumMember, nil
	default:
		return false, rejection.New(rejection.ConcreteCheckMismatch, "concrete equality kind is unsupported")
	}
}

func prependEvaluation(value evaluationValue, environment []evaluationValue) []evaluationValue {
	result := make([]evaluationValue, 0, len(environment)+1)
	result = append(result, value)
	result = append(result, environment...)
	return result
}

func concreteBoolError(err error, detail string) error {
	if err != nil {
		return err
	}
	return rejection.New(rejection.ConcreteCheckMismatch, detail)
}

func concreteIntError(err error, detail string) error {
	if err != nil {
		return err
	}
	return rejection.New(rejection.ConcreteCheckMismatch, detail)
}
