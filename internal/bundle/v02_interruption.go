package bundle

import (
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

func (in V02Inspection) checkAXInterruptions(doc axiomir.Document, inv evidenceInventory, batch batchV02, ledger *resourcebudget.Ledger) ([]V02SemanticCheck, []protocol.Digest) {
	var checks []V02SemanticCheck
	var resolved []protocol.Digest
	for _, entry := range batch.Executions {
		if ledger.ChargeSemanticSteps(1) != nil {
			break
		}
		run := inv.executions[entry.Execution]
		if run.Mode != replayMode || run.Result.Kind != "interrupted" || run.Rule != axReplayRules {
			continue
		}
		var source replaySourceV02
		var record interruptionV02
		if decodeCanonical(in.Blobs[inv.artifacts[run.Provenance].ContentDigest], &source) != nil ||
			decodeCanonical(in.Blobs[inv.artifacts[source.Observation].ContentDigest], &record) != nil {
			continue // The source check already owns malformed records.
		}
		parent := inv.executions[entry.Upstream.Execution]
		solve, ok := in.axCompletedSolve(inv, parent)
		if !ok || solve.capture.Terminal.Status != "sat" {
			continue
		}
		outcome := in.recheckAXInterruption(doc, inv, parent, run, solve, record, ledger)
		switch outcome {
		case "passed", "rejected":
			code := "state-support-checked"
			if outcome == "rejected" {
				code = "invalid-state-support"
			}
			checks = append(checks, axTargetCheck("state-support", outcome, code, run.Obligation,
				source.Observation, record.Policy, output(parent, "response")))
			resolved = append(resolved, inv.artifacts[source.Observation].ContentDigest)
		case "budget":
			checks = append(checks, axTargetCheck("state-support", "incomplete", "source-unavailable", run.Obligation, source.Observation))
		}
	}
	return checks, resolved
}

// Recheck only the independently reproducible cases in the scalar AX-B01
// slice. Production-only counters and other causes retain their unverified
// result even when their source bindings and declared budgets agree.
func (in V02Inspection) recheckAXInterruption(doc axiomir.Document, inv evidenceInventory, parent, run executionV02,
	solve axSolve, record interruptionV02, ledger *resourcebudget.Ledger) string {
	cause := record.Cause
	switch {
	case record.Stage == "replay" && cause.Kind == "resource-limit" && cause.Resource == "world-bytes":
		limit, err := strconv.ParseUint(cause.Limit, 10, 64)
		if err != nil {
			return ""
		}
		if err := in.verifyAXModel(doc, inv, parent, run, solve, ledger); err != nil {
			if ledger.Checkpoint() != nil {
				return "budget"
			}
			if code, _ := rejection.CodeOf(err); code == rejection.ConcreteCheckMismatch || code == axiomir.AXModelDuplicateKey {
				return "rejected"
			}
			return ""
		}
		if inv.artifacts[input(run, "world")].ByteLength > limit {
			return "passed"
		}
		return "rejected"
	case record.Stage == "model" &&
		(cause.Kind == "resource-limit" && cause.Resource == "world-bytes" ||
			cause.Kind == "input-error" && cause.Reason == "invalid-model"):
		const owner = "v0.2-ax-interruption-model"
		defer ledger.ReleaseLogical(owner)
		rebuilt, err := in.rebuildAXModel(doc, inv, parent, solve, ledger, owner, 0)
		if err != nil {
			if ledger.Checkpoint() != nil {
				return "budget"
			}
			if code, _ := rejection.CodeOf(err); code == axiomir.AXModelDuplicateKey {
				if cause.Kind == "input-error" {
					return "passed"
				}
				return "rejected"
			}
			return ""
		}
		limits := requestEnvelopeLimits
		limits.MaxItems, limits.Counter = axModelMaxItems, ledger
		encoded, err := encodeV02WithLimits(rebuilt.world, limits)
		if ledger.Checkpoint() != nil {
			return "budget"
		}
		if err != nil {
			return ""
		}
		if cause.Kind == "input-error" {
			// The audited invalid-model case is a malformed world. A fully
			// reconstructed, bounded world disproves that cause.
			if uint64(len(encoded)) <= rebuilt.budget.limits.WorldBytes {
				return "rejected"
			}
			return ""
		}
		if uint64(len(encoded)) > rebuilt.budget.limits.WorldBytes {
			return "passed"
		}
		return "rejected"
	default:
		return ""
	}
}
