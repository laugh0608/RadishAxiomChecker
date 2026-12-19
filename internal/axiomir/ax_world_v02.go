package axiomir

import (
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

// DecodeAXTableWorld checks the closed P4 scalar world representation. WF
// and Pre are checked by the evaluator over the resulting concrete values.
func (document Document) DecodeAXTableWorld(raw []byte, limits strictjson.Limits) (ConcreteWorld, error) {
	value, err := strictjson.ParseCanonical(raw, limits)
	if err != nil {
		return ConcreteWorld{}, err
	}
	tables, err := array(value)
	if err != nil {
		return ConcreteWorld{}, err
	}
	world := ConcreteWorld{Tables: make([]ConcreteTable, 0, len(tables))}
	for _, table := range tables {
		fields, err := object(table, "interface", "rows", "table_type")
		if err != nil {
			return ConcreteWorld{}, err
		}
		name, err := text(fields["interface"])
		if err != nil {
			return ConcreteWorld{}, err
		}
		tableType, err := digest(fields["table_type"])
		if err != nil {
			return ConcreteWorld{}, err
		}
		if document.inputTables[name] != tableType {
			return ConcreteWorld{}, rejection.New(rejection.ConcreteCheckMismatch, "world interface and table type differ")
		}
		values, err := array(fields["rows"])
		if err != nil {
			return ConcreteWorld{}, err
		}
		input := ConcreteTable{Name: name, Rows: make([]ConcreteRecord, 0, len(values))}
		for _, value := range values {
			row, err := decodeAXWorldRow(value)
			if err != nil {
				return ConcreteWorld{}, err
			}
			input.Rows = append(input.Rows, row)
		}
		world.Tables = append(world.Tables, input)
	}
	return world, nil
}

func decodeAXWorldRow(value strictjson.Value) (ConcreteRecord, error) {
	fields, err := object(value, "fields", "kind", "record_type")
	if err != nil {
		return ConcreteRecord{}, err
	}
	if err := requireText(fields["kind"], "record", rejection.UnknownTag, "unknown P4 row kind"); err != nil {
		return ConcreteRecord{}, err
	}
	record, err := digest(fields["record_type"])
	if err != nil {
		return ConcreteRecord{}, err
	}
	values, err := array(fields["fields"])
	if err != nil {
		return ConcreteRecord{}, err
	}
	row := ConcreteRecord{RecordType: record, Fields: make([]ConcreteField, 0, len(values))}
	for _, value := range values {
		field, err := object(value, "name", "value")
		if err != nil {
			return ConcreteRecord{}, err
		}
		name, err := text(field["name"])
		if err != nil {
			return ConcreteRecord{}, err
		}
		item, err := decodeAXWorldValue(field["value"])
		if err != nil {
			return ConcreteRecord{}, err
		}
		row.Fields = append(row.Fields, ConcreteField{Name: name, Value: item})
	}
	return row, nil
}

func decodeAXWorldValue(value strictjson.Value) (ConcreteValue, error) {
	tag, err := member(value, "kind")
	if err != nil {
		return ConcreteValue{}, err
	}
	kind, err := text(tag)
	if err != nil {
		return ConcreteValue{}, err
	}
	result := ConcreteValue{Kind: kind}
	switch kind {
	case "bool", "int", "text":
		fields, err := object(value, "kind", "value")
		if err != nil {
			return ConcreteValue{}, err
		}
		switch kind {
		case "bool":
			result.Bool, err = boolean(fields["value"])
		case "int":
			result.Integer, err = text(fields["value"])
		case "text":
			result.Text, err = text(fields["value"])
		}
		return result, err
	case "enum":
		fields, err := object(value, "enum_type", "kind", "member")
		if err != nil {
			return ConcreteValue{}, err
		}
		enum, err := digest(fields["enum_type"])
		if err != nil {
			return ConcreteValue{}, err
		}
		result.EnumType = enum
		result.EnumMember, err = text(fields["member"])
		return result, err
	default:
		return ConcreteValue{}, rejection.New(rejection.UnknownTag, "outside the scalar P4 world slice")
	}
}
