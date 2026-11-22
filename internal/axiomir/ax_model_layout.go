package axiomir

import (
	"cmp"
	"slices"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

type AXModelField struct {
	Name, Sort string
	Type       map[string]string
}

type AXModelInput struct {
	Name                string
	Node, Table, Record protocol.Digest
	Capacity            string
	Key                 []string
	Fields              []AXModelField
}

// AXModelInputs exposes the input layout of the checked scalar IR. Node order
// is the legacy query's input order; the external layout sorts ports by name.
func (d Document) AXModelInputs() []AXModelInput {
	inputs := make([]AXModelInput, 0, len(d.inputInterfaces))
	for _, id := range d.nodeOrder {
		node := d.nodes[id]
		if node.kind != "input" {
			continue
		}
		table := d.tables[node.tableType]
		input := AXModelInput{Name: node.port, Node: id, Table: node.tableType, Record: table.recordType,
			Capacity: table.capacity, Key: slices.Clone(table.primaryKey)}
		for name, field := range d.records[table.recordType].fields {
			value := field.typeInfo
			lane := AXModelField{Name: name, Type: map[string]string{}}
			switch value.kind {
			case boolValue:
				lane.Sort, lane.Type["kind"] = "Bool", "bool"
			case textValue:
				lane.Sort, lane.Type["kind"] = "Text", "text"
			case intValue:
				lane.Sort, lane.Type["kind"] = "Int", "int"
				lane.Type["lower"], lane.Type["upper"] = value.lower, value.upper
			case enumValue:
				lane.Sort, lane.Type["kind"] = "Int", "enum"
				lane.Type["enum_type"] = value.enumType.String()
			}
			input.Fields = append(input.Fields, lane)
		}
		slices.SortFunc(input.Fields, func(a, b AXModelField) int { return cmp.Compare(a.Name, b.Name) })
		inputs = append(inputs, input)
	}
	return inputs
}

func (d Document) AXModelTextLiterals() []string {
	values := map[string]bool{"": true}
	for _, node := range d.nodes {
		collectAXText(node.definition, values)
	}
	for _, contract := range d.contracts {
		collectAXText(contract.definition, values)
	}
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	slices.Sort(result)
	return result
}

func collectAXText(v strictjson.Value, values map[string]bool) {
	fields, _ := v.Members()
	for _, field := range fields {
		if op, ok := field.Value.Text(); field.Name == "op" && ok && op == "literal_text" {
			literal, _ := member(v, "value")
			value, _ := literal.Text()
			values[value] = true
		}
		collectAXText(field.Value, values)
	}
	items, _ := v.Items()
	for _, item := range items {
		collectAXText(item, values)
	}
}

// AXModelScalar maps a checked SMT scalar to the original input field type.
func (d Document) AXModelScalar(field AXModelField, scalar string) (ConcreteValue, error) {
	result := ConcreteValue{Kind: field.Type["kind"]}
	switch result.Kind {
	case "bool":
		result.Bool = scalar == "true"
	case "int":
		result.Integer = scalar
	case "text":
		result.Text = scalar
	case "enum":
		id, err := protocol.ParseDigest(field.Type["enum_type"])
		if err != nil {
			return ConcreteValue{}, err
		}
		index, err := strconv.Atoi(scalar)
		if err == nil && index >= 0 {
			for member, ordinal := range d.enums[id].memberOrder {
				if index == ordinal {
					result.EnumType, result.EnumMember = id, member
					return result, nil
				}
			}
		}
		return ConcreteValue{}, rejection.New(rejection.ConcreteCheckMismatch, "active model enum index is invalid")
	}
	return result, nil
}

// AXModelDuplicateKey identifies a decoded SAT world with equal typed keys.
const AXModelDuplicateKey rejection.Code = "ax-model-duplicate-key"

// AXOrderModelRows checks declaration-level types and sorts by typed primary
// keys. Pre and the target are checked separately by P4-B.
func (d Document) AXOrderModelRows(table *ConcreteTable) error {
	ty := d.tables[d.inputTables[table.Name]]
	type keyedRow struct {
		row ConcreteRecord
		key []concreteKeyPart
	}
	rows := make([]keyedRow, len(table.Rows))
	for i, row := range table.Rows {
		var check WorldCheck
		key, ok := d.checkConcreteRecord(&check, row, ty, d.records[ty.recordType])
		if !ok || len(check.Violations) != 0 {
			return rejection.New(rejection.ConcreteCheckMismatch, "active model row violates declared IR types")
		}
		rows[i] = keyedRow{row, key}
	}
	slices.SortFunc(rows, func(a, b keyedRow) int { return compareConcreteKeys(a.key, b.key) })
	for i, row := range rows {
		if i > 0 && compareConcreteKeys(rows[i-1].key, row.key) == 0 {
			return rejection.New(AXModelDuplicateKey, "active model rows have a duplicate key")
		}
		table.Rows[i] = row.row
	}
	return nil
}
