package bundle

import (
	"encoding/json"
	"slices"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

const axBackendClaim = "The scoped backend is sound for the bound unsat query."
const axGeneratorClaim = "Every valid violating world has a satisfying query assignment."

type axAttestation struct {
	execution, query, request, response, backendTrust string
	assumptions                                       []string
}

type axUnresolved struct{ execution, reason string }

type axTargetHistory struct {
	attestation *axAttestation
	violation   *axViolation
	unresolved  []axUnresolved
	partial     bool
	conflict    bool
}

func (in V02Inspection) checkAXReplayHistory(doc axiomir.Document, inv evidenceInventory, batch batchV02,
	targets map[string]axiomir.ObligationDefinition, ledger *resourcebudget.Ledger) []V02SemanticCheck {
	var checks []V02SemanticCheck
	histories := map[string]*axTargetHistory{}
	trust := axHistoryTrustIndex(inv)
	// verifyBatch has already established numerical ordinals and adjacent
	// SAT/replay pairs. Only the terminal execution of a pair is an attempt.
	for _, entry := range batch.Executions {
		if ledger.ChargeSemanticSteps(1) != nil {
			return checks
		}
		run := inv.executions[entry.Execution]
		if !axReplayTarget(targets[run.Obligation].Kind) {
			continue
		}
		history := histories[run.Obligation]
		if history == nil {
			history = &axTargetHistory{}
			histories[run.Obligation] = history
		}
		var check *V02SemanticCheck
		if run.Mode == solveMode {
			check = in.recordAXSolve(inv, batch.ProofPolicy, entry, run, trust, history)
		} else {
			check = in.recordAXReplay(doc, inv, entry, run, targets[run.Obligation], ledger, history)
		}
		if check != nil {
			checks = append(checks, *check)
		}
		if proof, counterexample := history.attestation, history.violation; proof != nil && counterexample != nil && !history.conflict {
			history.conflict = true
			checks = append(checks, axTargetCheck("proof-support", "rejected", "proof-support-mismatch", run.Obligation,
				proof.request, proof.response, counterexample.observation))
		}
	}
	ev, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return checks
	}
	for _, row := range ev.Obligations {
		if ledger.ChargeSemanticSteps(1) != nil {
			return checks
		}
		if history := histories[row.ID]; history != nil && !history.conflict {
			checks = append(checks, in.checkAXHistoryResult(doc, inv, row, history))
		}
	}
	return checks
}

func axReplayTarget(kind string) bool {
	switch kind {
	case "numeric-range", "totality", "key-cardinality", "contract-guarantee", "row-coverage":
		return true
	default:
		return false
	}
}

type axTrustScope struct{ category, kind, ref string }

func axHistoryTrustIndex(inv evidenceInventory) map[axTrustScope]string {
	index := make(map[axTrustScope]string, len(inv.trustRows))
	claims := map[string]string{"host-runtime": hostTrustClaim, "proof-backend": axBackendClaim, "production-generator": axGeneratorClaim}
	for id, trust := range inv.trustRows {
		if claim, ok := claims[trust.Category]; ok && claim == trust.Claim && len(trust.Mitigations) == 0 {
			index[axTrustScope{trust.Category, trust.Scope.Kind, trust.Scope.Ref}] = id
		}
	}
	return index
}

func (in V02Inspection) recordAXSolve(inv evidenceInventory, policy string, entry batchEntryV02, run executionV02,
	trust map[axTrustScope]string, history *axTargetHistory) *V02SemanticCheck {
	if run.Result.Kind == "interrupted" {
		reason := axAttemptReason(run.Result.Code)
		if reason != "" {
			history.unresolved = append(history.unresolved, axUnresolved{entry.Execution, reason})
		} else {
			history.partial = true
		}
		check := in.checkAXSolveInterruption(inv, entry, run)
		return &check
	}
	solve, ok := in.axCompletedSolve(inv, run)
	if !ok {
		history.partial = true
		check := axTargetCheck("state-support", "incomplete", "source-unavailable", run.Obligation, entry.Provenance)
		return &check
	}
	response := output(run, "response")
	switch solve.capture.Terminal.Status {
	case "sat":
		return nil
	case "unknown":
		if string(solve.stdout) == "unknown\n" {
			history.unresolved = append(history.unresolved, axUnresolved{entry.Execution, "indeterminate"})
			return nil
		}
	case "unsat":
		if string(solve.stdout) != "unsat\n" {
			break
		}
		if policy == "certificate-required" {
			history.unresolved = append(history.unresolved, axUnresolved{entry.Execution, "incomplete-certificate"})
			return nil
		}
		backend := trust[axTrustScope{"proof-backend", "tool", run.Tool}]
		generator := trust[axTrustScope{"production-generator", "execution", entry.Execution}]
		host := trust[axTrustScope{"host-runtime", "execution", entry.Execution}]
		if backend == "" || generator == "" || host == "" {
			check := axTargetCheck("proof-support", "rejected", "proof-support-mismatch", run.Obligation, entry.Provenance, response)
			return &check
		}
		ids := []string{backend, generator, host}
		slices.Sort(ids)
		history.attestation = &axAttestation{entry.Execution, input(run, "query"), entry.Request, response, backend, ids}
		return nil
	}
	if solve.capture.Terminal.Status == "unknown" {
		history.partial = true
		check := axTargetCheck("state-support", "incomplete", "source-unavailable", run.Obligation, response)
		return &check
	}
	check := axTargetCheck("proof-support", "rejected", "proof-support-mismatch", run.Obligation, entry.Provenance, response)
	return &check
}

func (in V02Inspection) recordAXReplay(doc axiomir.Document, inv evidenceInventory, entry batchEntryV02, run executionV02,
	target axiomir.ObligationDefinition, ledger *resourcebudget.Ledger, history *axTargetHistory) *V02SemanticCheck {
	var source replaySourceV02
	if decodeCanonical(in.Blobs[inv.artifacts[run.Provenance].ContentDigest], &source) != nil {
		history.partial = true
		return nil
	}
	if run.Result.Kind == "interrupted" {
		if reason := axAttemptReason(source.Terminal.Code); reason != "" {
			history.unresolved = append(history.unresolved, axUnresolved{entry.Execution, reason})
		} else {
			history.partial = true
		}
		return nil // Structured cause verification reports its own result.
	}
	check, violation := in.checkAXReplay(doc, inv, entry, run, target, ledger)
	if check == nil {
		history.partial = true
		return nil
	}
	if check.Outcome == "passed" && violation != nil {
		history.violation = violation
	} else if reason := axAttemptReason(source.Terminal.Outcome); reason != "" {
		history.unresolved = append(history.unresolved, axUnresolved{entry.Execution, reason})
	} else {
		history.partial = true
	}
	return check
}

func (in V02Inspection) checkAXHistoryResult(doc axiomir.Document, inv evidenceInventory, row evidenceEntryV02,
	history *axTargetHistory) V02SemanticCheck {
	proof, counterexample := history.attestation, history.violation
	evidence := in.Request.Evidence.String()
	if history.partial {
		return axTargetCheck("state-support", "incomplete", "source-unavailable", row.ID, evidence)
	}
	if proof != nil {
		expected := map[string]any{
			"kind": "proved", "assumptions": proof.assumptions,
			"support": map[string]string{"kind": "backend-attestation", "execution": proof.execution,
				"query": proof.query, "response": proof.response, "trust": proof.backendTrust},
		}
		if !matchesV02(row.Result, expected) {
			return axTargetCheck("proof-support", "rejected", "proof-support-mismatch", row.ID, proof.request, proof.response, evidence)
		}
		if in.Request.AssurancePolicy.ProofSupport == "certificate-required" {
			return axTargetCheck("proof-support", "incomplete", "attestation-not-allowed", row.ID, proof.response)
		}
		check := axTargetCheck("proof-support", "trusted", "verification-checked", row.ID, proof.request, proof.query, proof.response)
		for _, id := range proof.assumptions {
			pin, _ := protocol.ParseDigest(id)
			check.Trust = append(check.Trust, pin)
		}
		return check
	}
	if counterexample != nil {
		if !matchesAXFailure(row.Result, doc, inv, row.ID, *counterexample) {
			return axTargetCheck("counterexample-replay", "rejected", "counterexample-invalid", row.ID, counterexample.observation, evidence)
		}
		return axTargetCheck("state-support", "passed", "state-support-checked", row.ID, counterexample.observation)
	}
	if reason, attempts := axLatestUnresolved(history.unresolved); reason != "" &&
		matchesV02(row.Result, map[string]any{"kind": "unknown", "reason": reason, "attempts": attempts}) {
		if reason == "incomplete-certificate" {
			return axTargetCheck("proof-support", "incomplete", "certificate-incomplete", row.ID, evidence)
		}
		return axTargetCheck("state-support", "passed", "state-support-checked", row.ID, evidence)
	}
	return axTargetCheck("state-support", "rejected", "invalid-state-support", row.ID, evidence)
}

func axLatestUnresolved(history []axUnresolved) (string, []string) {
	if len(history) == 0 {
		return "", nil
	}
	reason := history[len(history)-1].reason
	attempts := make([]string, 0, len(history))
	for _, attempt := range history {
		if attempt.reason == reason {
			attempts = append(attempts, attempt.execution)
		}
	}
	slices.Sort(attempts)
	return reason, attempts
}

func axAttemptReason(code string) string {
	switch code {
	case "backend-unknown", "input-rejected", "pre-rejected", "target-not-violated":
		return "indeterminate"
	case "certificate-unavailable":
		return "incomplete-certificate"
	case "cleanup", "exit", "model-decode", "protocol", "replay-error", "streams-incomplete":
		return "operational-error"
	case "component-limit", "memory", "stderr-limit", "stdout-limit":
		return "resource-exhausted"
	case "deadline":
		return "timeout"
	case "tool-unavailable":
		return "backend-unavailable"
	case "unsupported":
		return "unsupported"
	default:
		return ""
	}
}

// Deadline is corroborated by its bound request budget and timed capture.
// Other outer failure classifications still require independent qualification.
func (in V02Inspection) checkAXSolveInterruption(inv evidenceInventory, entry batchEntryV02, run executionV02) V02SemanticCheck {
	if run.Result.Code != "deadline" {
		return axTargetCheck("state-support", "incomplete", "source-unavailable", run.Obligation, entry.Provenance)
	}
	mismatch := axTargetCheck("state-support", "rejected", "invalid-state-support", run.Obligation, entry.Provenance)
	var capture solveSourceV02
	var request solverRequestV02
	var observation struct {
		Started   bool
		ElapsedMS string `json:"elapsed_ms"`
		Failures  []struct {
			Code string
			AtMS string `json:"at_ms"`
		}
	}
	if decodeCanonical(in.Blobs[inv.artifacts[entry.Provenance].ContentDigest], &capture) != nil ||
		decodeCanonical(in.Blobs[inv.artifacts[entry.Request].ContentDigest], &request) != nil ||
		json.Unmarshal(in.Blobs[inv.artifacts[capture.Observation].ContentDigest], &observation) != nil {
		return mismatch
	}
	mismatch.Artifacts = append(mismatch.Artifacts, inv.artifacts[capture.Observation].ContentDigest)
	var limits struct {
		Outer struct {
			Wall string `json:"wall_clock_ms"`
		} `json:"process_outer"`
	}
	if json.Unmarshal(request.Limits, &limits) != nil || !observation.Started || len(observation.Failures) == 0 {
		return mismatch
	}
	limit := limits.Outer.Wall
	if !slices.Contains(run.Limits, limitV02{"outer-wall-clock", "millisecond", limit}) {
		return mismatch
	}
	deadline, a := strconv.ParseUint(limit, 10, 64)
	elapsed, b := strconv.ParseUint(observation.ElapsedMS, 10, 64)
	first := observation.Failures[0]
	at, c := strconv.ParseUint(first.AtMS, 10, 64)
	if a != nil || b != nil || c != nil || !canonicalUint(limit) || !canonicalUint(observation.ElapsedMS) ||
		!canonicalUint(first.AtMS) || first.Code != "deadline" || at < deadline || at > elapsed {
		return mismatch
	}
	for _, failure := range observation.Failures[1:] {
		tick, err := strconv.ParseUint(failure.AtMS, 10, 64)
		if err != nil || !canonicalUint(failure.AtMS) || tick < at || tick > elapsed {
			return mismatch
		}
	}
	return axTargetCheck("state-support", "passed", "state-support-checked", run.Obligation, capture.Observation)
}
