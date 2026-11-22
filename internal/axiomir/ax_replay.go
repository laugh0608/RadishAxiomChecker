package axiomir

import (
	"bytes"
	"cmp"
	"math/big"
	"math/bits"
	"slices"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
)

type AXTableReplay struct {
	Outcome string
	Detail  map[string]any
}

type axReplayNode struct {
	candidate ConcreteTable
	cause     map[string]any
	keyFault  map[string]any
	ready     bool
}

// ReplayAXTable computes the addressed obligation over an independently
// interpreted scalar world. A blocked input never produces a target result.
func (document Document) ReplayAXTable(target ObligationDefinition, world ConcreteWorld, limits ExecutionLimits) (AXTableReplay, error) {
	if limits.Owner == "" {
		limits.Owner = "axiom-ir-v0.2-replay"
	}
	defer limits.Ledger.ReleaseLogical(limits.Owner)
	logicalBytes := concreteWorldLogicalBytes(world)
	if err := limits.chargeAXMemory(logicalBytes); err != nil {
		return AXTableReplay{}, err
	}
	if !document.CheckCompleteInputWorld(world).WellFormed {
		return AXTableReplay{Outcome: "input-rejected"}, nil
	}

	trace := &axExpressionTrace{target: target}
	evaluator := concreteEvaluator{document: document, input: world, maxSteps: limits.MaxSemanticSteps, ledger: limits.Ledger, replay: trace}
	var blocked AXTableReplay
	for _, id := range document.assumeContracts {
		value, err := evaluator.evaluateAXFormula(id)
		fault, failed := err.(*axRangeFault)
		if err != nil && !failed {
			return AXTableReplay{}, err
		}
		if blocked.Outcome == "" && (failed || !value) {
			reason, location := "false", axLocation{Anchor: id.String(), Path: []string{"expression"}, Context: []axRowContext{}}
			if failed {
				reason, location = "fault", fault.location
			}
			blocked = AXTableReplay{"pre-rejected", map[string]any{"kind": "pre-rejected", "contract": id.String(), "reason": reason, "location": location}}
		}
	}
	if blocked.Outcome != "" {
		return blocked, nil
	}

	nodes, tables, programFault, err := evaluator.executeAXGraph(limits, logicalBytes)
	if err != nil {
		return AXTableReplay{}, err
	}

	id := target.Subject.ID
	node := nodes[id]
	observation := map[string]any{"kind": target.Kind}
	var witness map[string]any
	switch target.Kind {
	case "numeric-range", "contract-guarantee":
		if programFault == nil && document.contracts[id].role == "guarantee" {
			for _, name := range document.outputInterfaces {
				table := tables[document.outputNodes[name]]
				table.Name = name
				evaluator.output.Tables = append(evaluator.output.Tables, table)
			}
			value, err := evaluator.evaluateAXFormula(id)
			fault, failed := err.(*axRangeFault)
			if err != nil && !failed {
				return AXTableReplay{}, err
			}
			if target.Kind == "contract-guarantee" && (failed || !value) {
				reason, location := "false", axLocation{Anchor: id.String(), Path: []string{"expression"}, Context: []axRowContext{}}
				if failed {
					reason, location = "formula-fault", fault.location
				}
				witness = map[string]any{"kind": target.Kind, "contract": id.String(), "reason": reason, "cause": location}
			}
		}
		if target.Kind == "numeric-range" {
			observation["instances"] = strconv.FormatUint(trace.instances, 10)
			witness = trace.witness
		} else {
			observation["contract"], observation["program_ok"], observation["formula_ok"], observation["value"] = id.String(), true, true, true
			if programFault != nil {
				witness = map[string]any{"kind": target.Kind, "contract": id.String(), "reason": "program-fault", "cause": programFault}
			}
		}
	case "totality":
		observation["node"], observation["ok"] = id.String(), true
		if node.cause != nil {
			witness = map[string]any{"kind": target.Kind, "node": id.String(), "cause": node.cause}
		}
	case "key-cardinality", "row-coverage":
		observation["node"], observation["ready"] = id.String(), node.ready
		if !node.ready {
			observation["cause"] = node.cause
		} else if target.Kind == "key-cardinality" {
			observation["unique"], observation["capacity"] = true, true
			witness = node.keyFault
		} else {
			tables[id] = node.candidate // Coverage observes rows before the node's own capacity check.
			forward, backward, err := document.replayCoverage(id, ProgramExecution{nodes: tables}, &evaluator)
			if err != nil {
				return AXTableReplay{}, err
			}
			if !forward || !backward {
				return AXTableReplay{}, rejection.New(unsupportedV02, "coverage violation is outside the legal scalar map/filter slice")
			}
			observation["forward"], observation["backward"] = forward, backward
		}
	default:
		return AXTableReplay{}, rejection.New(unsupportedV02, "target is outside the AX-B01 replay slice")
	}
	if witness != nil {
		return AXTableReplay{"target-violated", map[string]any{"kind": "target-violated", "witness": witness}}, nil
	}
	return AXTableReplay{"target-not-violated", map[string]any{"kind": "target-not-violated", "observation": observation}}, nil
}

func (evaluator *concreteEvaluator) evaluateAXFormula(id protocol.Digest) (bool, error) {
	expression, err := member(evaluator.document.contracts[id].definition, "expression")
	if err != nil {
		return false, err
	}
	evaluator.replay.anchor = id
	value, err := evaluator.evaluateChild(expression, nil, "expression")
	if err != nil || value.kind != boolValue {
		return false, concreteBoolError(err, "replay formula evaluation requires Bool")
	}
	return value.truth, nil
}

func (evaluator *concreteEvaluator) executeAXGraph(limits ExecutionLimits, logicalBytes uint64) (map[protocol.Digest]axReplayNode, map[protocol.Digest]ConcreteTable, map[string]any, error) {
	document := evaluator.document
	order, err := document.executionOrder()
	if err != nil {
		return nil, nil, nil, err
	}
	depth := make(map[protocol.Digest]int, len(order))
	for _, id := range order {
		for _, predecessor := range document.nodes[id].predecessors {
			depth[id] = max(depth[id], depth[predecessor]+1)
		}
	}
	slices.SortFunc(order, func(a, b protocol.Digest) int {
		if d := cmp.Compare(depth[a], depth[b]); d != 0 {
			return d
		}
		return bytes.Compare(a[:], b[:])
	})

	inputs := make(map[string]ConcreteTable, len(evaluator.input.Tables))
	for _, table := range evaluator.input.Tables {
		inputs[table.Name] = table
	}
	nodes := make(map[protocol.Digest]axReplayNode, len(order))
	tables := make(map[protocol.Digest]ConcreteTable, len(order))
	var firstFault map[string]any
	for _, id := range order {
		if err := evaluator.step(); err != nil {
			return nil, nil, nil, err
		}
		node := document.nodes[id]
		if node.kind != "input" && node.kind != "filter" && node.kind != "map" {
			return nil, nil, nil, rejection.New(unsupportedV02, "node is outside the AX-B01 replay slice")
		}
		result := axReplayNode{}
		if node.kind != "input" {
			source := node.predecessors[0]
			if cause := nodes[source].cause; cause != nil {
				result.cause = map[string]any{"kind": "dependency", "node": id.String(), "source": source.String(), "cause": cause}
			}
		}
		if result.cause == nil {
			evaluator.replay.anchor = id
			table, err := document.executeNode(id, node, tables, inputs, evaluator)
			switch fault := err.(type) {
			case nil:
				result.candidate, result.ready = table, true
				if node.kind != "input" {
					if err := evaluator.checkAXCandidate(id, node, &result); err != nil {
						return nil, nil, nil, err
					}
				}
				if result.cause == nil {
					tables[id] = table
				}
				logicalBytes = saturatingAdd(logicalBytes, concreteTableLogicalBytes(table))
			case *axRangeFault:
				result.cause = map[string]any{"kind": "range", "location": fault.location}
			default:
				return nil, nil, nil, err
			}
		}
		if err := limits.chargeAXMemory(logicalBytes); err != nil {
			return nil, nil, nil, err
		}
		if firstFault == nil {
			firstFault = result.cause
		}
		nodes[id] = result
	}
	return nodes, tables, firstFault, nil
}

func (limits ExecutionLimits) chargeAXMemory(bytes uint64) error {
	if limits.MaxLogicalBytes == 0 || bytes > limits.MaxLogicalBytes {
		return rejection.New(rejection.ResourceLimit, "AX-B01 replay exceeds its logical-memory limit")
	}
	return limits.Ledger.AcquireLogical(limits.Owner, bytes)
}

func (evaluator *concreteEvaluator) checkAXCandidate(id protocol.Digest, node nodeDefinition, result *axReplayNode) error {
	table := evaluator.document.tables[node.tableType]
	rows := result.candidate.Rows
	type keyedRow struct {
		row ConcreteRecord
		key []concreteKeyPart
	}
	work := uint64(len(rows)) * uint64(len(table.primaryKey)) * uint64(4*bits.Len(uint(len(rows)))+1)
	if err := evaluator.chargeSteps(work); err != nil {
		return err
	}
	keyed := make([]keyedRow, 0, len(rows))
	for _, row := range rows {
		check := WorldCheck{Anchored: true}
		key, valid := evaluator.document.checkConcreteRecord(&check, row, table, evaluator.document.records[table.recordType])
		if !valid || len(check.Violations) != 0 {
			return rejection.New(rejection.ConcreteCheckMismatch, "interpreted replay row violates its declared type")
		}
		keyed = append(keyed, keyedRow{row, key})
	}
	slices.SortStableFunc(keyed, func(a, b keyedRow) int { return compareConcreteKeys(a.key, b.key) })
	for i, item := range keyed {
		rows[i] = item.row
		if result.keyFault == nil && i > 0 && compareConcreteKeys(keyed[i-1].key, item.key) == 0 {
			key, err := evaluator.axReplayKey(item.row, table.primaryKey)
			if err != nil {
				return err
			}
			result.keyFault = map[string]any{"kind": "key-cardinality", "node": id.String(), "reason": "duplicate-key",
				"rows": []string{strconv.Itoa(i - 1), strconv.Itoa(i)}, "key": key}
		}
	}
	capacity, ok := new(big.Int).SetString(table.capacity, 10)
	if !ok {
		return rejection.New(rejection.ConcreteCheckMismatch, "replay table capacity is unavailable")
	}
	if new(big.Int).SetUint64(uint64(len(rows))).Cmp(capacity) > 0 {
		actual := strconv.Itoa(len(rows))
		result.cause = map[string]any{"kind": "capacity", "node": id.String(), "actual_rows": actual, "declared_capacity": table.capacity}
		if result.keyFault == nil {
			result.keyFault = map[string]any{"kind": "key-cardinality", "node": id.String(), "reason": "capacity",
				"actual_rows": actual, "declared_capacity": table.capacity}
		}
	}
	return nil
}
