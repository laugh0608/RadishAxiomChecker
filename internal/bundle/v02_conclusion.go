package bundle

import (
	"encoding/json"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

type axStateHeader struct{ Kind string }

// Verify the document's aggregation separately from the underlying support.
// The latter supplies per-obligation findings and remains necessary to accept.
func (in V02Inspection) checkAXConclusion(inv evidenceInventory, targets map[string]axiomir.ObligationDefinition,
	checks []V02SemanticCheck, ledger *resourcebudget.Ledger) []V02SemanticCheck {
	ev, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return checks
	}
	evidence := in.Request.Evidence.String()
	supported := map[protocol.Digest]bool{}
	for _, check := range checks {
		if (check.Outcome == "passed" || check.Outcome == "trusted") &&
			(check.Kind == "proof-support" || check.Kind == "concrete-check-replay" || check.Kind == "state-support") {
			for _, pin := range check.Obligations {
				supported[pin] = true
			}
		}
	}
	var goodStates = true
	failed, unknown := []string{}, []string{}
	for _, row := range ev.Obligations {
		if ledger.ChargeSemanticSteps(1) != nil {
			return checks
		}
		target, core := targets[row.ID]
		state, valid := checkAXState(inv, row, target, core)
		if !valid {
			checks = append(checks, axTargetCheck("state-support", "rejected", "invalid-state-support", row.ID, evidence))
			goodStates = false
			continue
		}
		if !core {
			continue
		}
		switch state {
		case "failed":
			failed = append(failed, row.ID)
		case "unknown":
			unknown = append(unknown, row.ID)
		}
		pin, _ := protocol.ParseDigest(row.ID)
		if !supported[pin] {
			checks = append(checks, axTargetCheck("state-support", "incomplete", "source-unavailable", row.ID, evidence))
		}
	}
	if !goodStates {
		return checks
	}
	kind, refs := axProgramConclusion(failed, unknown)
	check := axTargetCheck("conclusion-recompute", "passed", "result-aggregation", "", evidence)
	for _, ref := range refs {
		pin, _ := protocol.ParseDigest(ref)
		check.Obligations = append(check.Obligations, pin)
	}
	if !matchesV02(ev.Conclusion, map[string]any{"kind": kind, "refs": refs}) {
		check.Outcome, check.Code = "rejected", "conclusion-mismatch"
	}
	checks = append(checks, check)
	if len(failed) == 0 {
		checks = append(checks, axTargetCheck("counterexample-replay", "passed", "verification-checked", "", evidence))
	}
	if len(ev.Uncovered) != 0 {
		checks = append(checks, axTargetCheck("state-support", "incomplete", "source-unavailable", "", evidence))
	}
	return checks
}

func axProgramConclusion(failed, unknown []string) (string, []string) {
	switch {
	case len(failed) != 0:
		return "violated", failed
	case len(unknown) != 0:
		return "inconclusive", unknown
	default:
		return "satisfied", []string{}
	}
}

func checkAXState(inv evidenceInventory, row evidenceEntryV02, target axiomir.ObligationDefinition, core bool) (string, bool) {
	var header axStateHeader
	if json.Unmarshal(row.Result, &header) != nil {
		return "", false
	}
	if !core {
		var def struct{ Subject struct{ Scope string } }
		if json.Unmarshal(row.Definition, &def) != nil {
			return "", false
		}
		_, present := inv.trustRows[def.Subject.Scope]
		return header.Kind, present && matchesV02(row.Result, map[string]string{"kind": "trusted", "trust": def.Subject.Scope})
	}
	switch header.Kind {
	case "proved":
		var state struct {
			Kind        string
			Assumptions []string
			Support     json.RawMessage
		}
		var support struct{ Kind, Execution string }
		valid := target.Expectation == "prove" && decodeStructure(row.Result, &state) == nil &&
			coreValidAssumptions(state.Assumptions, inv) && json.Unmarshal(state.Support, &support) == nil &&
			inv.executions[support.Execution].Obligation == row.ID
		return header.Kind, valid && (support.Kind == "backend-attestation" || support.Kind == "kernel-replay" || support.Kind == "certificate")
	case "checked":
		var state struct {
			Kind, Execution        string
			Assumptions, Artifacts []string
		}
		return header.Kind, target.Expectation == "check" && decodeStructure(row.Result, &state) == nil &&
			coreValidAssumptions(state.Assumptions, inv) && inv.executions[state.Execution].Obligation == row.ID
	case "failed":
		var state struct {
			Kind, Execution string
			Assumptions     []string
			Counterexample  json.RawMessage
		}
		return header.Kind, decodeStructure(row.Result, &state) == nil && len(state.Counterexample) != 0 &&
			coreValidAssumptions(state.Assumptions, inv) && inv.executions[state.Execution].Obligation == row.ID
	case "unknown":
		var state struct {
			Kind, Reason string
			Attempts     []string
		}
		if decodeStructure(row.Result, &state) != nil || len(state.Attempts) == 0 || !axUnknownReason(state.Reason) {
			return header.Kind, false
		}
		previous := ""
		for _, id := range state.Attempts {
			if id <= previous || inv.executions[id].Obligation != row.ID {
				return header.Kind, false
			}
			previous = id
		}
		return header.Kind, true
	default:
		return header.Kind, false
	}
}

func axUnknownReason(reason string) bool {
	switch reason {
	case "indeterminate", "incomplete-certificate", "operational-error", "resource-exhausted",
		"timeout", "backend-unavailable", "unsupported":
		return true
	default:
		return false
	}
}
