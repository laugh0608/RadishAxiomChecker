package bundle

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

const axSolverProfile = "axiom-p4-cvc5-1.3.4-query0.3-model-v0.1"
const axQueryProfile = "axiom-p3-map-filter-query-v0.5"
const axQueryRules = "sha256:9a766e5b3e29b6cf5e2a6ac6f54b7d07e1c422e7be0cd5a4eabeb0ab89030aa3"
const axSolverRules = "sha256:f34d5a57434d9783ebff7aba0153c47c14c93a9317bb083409445be5dbf5cf9b"
const axReplayRules = "sha256:238568bf79bdced0a15996ba51d05defcaf1ef943a14cb07b5f9fb6f3c76cff6"

type axAttestation struct{ request, response string }
type axViolation struct {
	execution, observation string
	world, witness         []byte
}
type axSolve struct {
	request solverRequestV02
	capture solveSourceV02
	stdout  []byte
}

func (in V02Inspection) checkAXReplayHistory(doc axiomir.Document, inv evidenceInventory, batch batchV02,
	targets map[string]axiomir.ObligationDefinition, ledger *resourcebudget.Ledger) []V02SemanticCheck {
	var checks []V02SemanticCheck
	unsat := map[string]axAttestation{}
	replays := map[string]*axViolation{}
	supported := func(run executionV02) bool {
		if run.Result.Kind != "completed" {
			return false
		}
		switch targets[run.Obligation].Kind {
		case "numeric-range", "totality", "key-cardinality", "contract-guarantee", "row-coverage":
			return true
		}
		return false
	}
	for _, entry := range batch.Executions {
		if ledger.Checkpoint() != nil {
			break
		}
		run := inv.executions[entry.Execution]
		if !supported(run) {
			continue
		}
		if run.Mode == solveMode {
			solve, ok := in.axCompletedSolve(inv, run)
			if ok && solve.capture.Terminal.Status == "unsat" && string(solve.stdout) == "unsat\n" &&
				batch.ProofPolicy == "attestation-allowed" && axScopedUnsatTrust(inv, entry.Execution, run.Tool) {
				unsat[run.Obligation] = axAttestation{entry.Request, output(run, "response")}
			}
			continue
		}
		check, violation := in.checkAXReplay(doc, inv, entry, run, targets[run.Obligation], ledger)
		if check != nil {
			checks = append(checks, *check)
			if check.Outcome == "passed" {
				replays[entry.Execution] = violation
			}
		}
	}

	for _, entry := range batch.Executions {
		violation := replays[entry.Execution]
		run := inv.executions[entry.Execution]
		if attestation, exists := unsat[run.Obligation]; violation != nil && exists {
			checks = append(checks, axTargetCheck("proof-support", "rejected", "proof-support-mismatch",
				run.Obligation, attestation.request, entry.Request, attestation.response, violation.observation))
		}
	}

	ev, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return checks
	}
	for _, row := range ev.Obligations {
		var status struct{ Kind, Execution string }
		if json.Unmarshal(row.Result, &status) != nil || status.Kind != "failed" {
			continue
		}
		violation, checked := replays[status.Execution]
		run := inv.executions[status.Execution]
		if checked && (violation == nil || row.ID != run.Obligation || !matchesAXFailure(row.Result, doc, inv, row.ID, *violation)) {
			checks = append(checks, axTargetCheck("counterexample-replay", "rejected", "counterexample-invalid",
				row.ID, output(run, "target-replay"), in.Request.Evidence.String()))
		}
	}

	return checks
}

func axScopedUnsatTrust(inv evidenceInventory, execution, tool string) bool {
	var backend, generator bool
	for _, trust := range inv.trustRows {
		if len(trust.Mitigations) != 0 {
			continue
		}
		switch trust.Category {
		case "proof-backend":
			backend = backend || trust.Scope.Kind == "tool" && trust.Scope.Ref == tool &&
				trust.Claim == "The scoped backend is sound for the bound unsat query."
		case "production-generator":
			generator = generator || trust.Scope.Kind == "execution" && trust.Scope.Ref == execution &&
				trust.Claim == "Every valid violating world has a satisfying query assignment."
		}
	}
	return inv.hostTrust[execution] && backend && generator
}

// The exchange layer has already authenticated the entire batch, request,
// capture and response bindings. Here only a clean, complete capture qualifies.
func (in V02Inspection) axCompletedSolve(inv evidenceInventory, run executionV02) (axSolve, bool) {
	var out axSolve
	if run.Mode != solveMode || run.Result.Kind != "completed" || run.Rule != axSolverRules {
		return out, false
	}
	read := func(pin string, dst any) bool {
		return decodeCanonical(in.Blobs[inv.artifacts[pin].ContentDigest], dst) == nil
	}
	var observation struct {
		Format, Version, Scope, Invocation, Request, Source string
		ElapsedMS                                           string `json:"elapsed_ms"`
		Cleanup                                             string
		Exit, Failures                                      json.RawMessage
		Scheduled, Started                                  bool
		Stdin, Stdout, Stderr                               referenceV02
		StdoutObserved                                      string `json:"stdout_observed"`
		StderrObserved                                      string `json:"stderr_observed"`
	}
	var response struct {
		Format, Version, Request string
		OuterTermination         string `json:"outer_termination"`
		Exit                     json.RawMessage
		Stdout, Stderr           responseStreamV02
	}
	if !read(input(run, "request"), &out.request) || !read(run.Provenance, &out.capture) ||
		!read(out.capture.Observation, &observation) || !read(output(run, "response"), &response) {
		return out, false
	}
	request := out.request
	var tool struct {
		Acceptance              string `json:"acceptance_record_digest"`
		Payload                 string `json:"payload_digest"`
		Name, Version, Platform string
	}
	if request.Query.ByteLength != strconv.FormatUint(inv.artifacts[input(run, "query")].ByteLength, 10) ||
		request.Profile != axSolverProfile || request.Rules != axSolverRules || request.Query.Rules != axQueryRules ||
		request.Query.EncodingProfile != axQueryProfile || request.Query.Dialect != "SMT-LIB-2.6/QF_UFLIA" ||
		request.Binding.Semantics != "sha256:"+axiomir.SemanticsV02 || decodeStructure(request.Tool, &tool) != nil ||
		tool.Acceptance != out.capture.Launch["acceptance"] || tool.Payload != out.capture.Launch["archive"] ||
		inv.tools[run.Tool].Artifact != out.capture.Launch["cli"] ||
		!observation.Started || observation.Cleanup != "confirmed-empty" || string(observation.Failures) != "[]" ||
		string(observation.Exit) != `{"code":"0","kind":"exited"}` || !bytes.Equal(observation.Exit, response.Exit) ||
		observation.Stdin != (referenceV02{Kind: "complete", Artifact: input(run, "query")}) {
		return out, false
	}
	out.stdout = in.Blobs[inv.artifacts[out.capture.Stdout.Artifact].ContentDigest]
	stderr := in.Blobs[inv.artifacts[out.capture.Stderr.Artifact].ContentDigest]
	if !utf8.Valid(stderr) || response.Stdout.Length != strconv.Itoa(len(out.stdout)) ||
		response.Stderr.Length != strconv.Itoa(len(stderr)) ||
		observation.StdoutObserved != response.Stdout.Length || observation.StderrObserved != response.Stderr.Length {
		return out, false
	}
	return out, true
}

func (in V02Inspection) checkAXReplay(doc axiomir.Document, inv evidenceInventory, entry batchEntryV02,
	run executionV02, target axiomir.ObligationDefinition, ledger *resourcebudget.Ledger) (*V02SemanticCheck, *axViolation) {
	parent := inv.executions[entry.Upstream.Execution]
	solve, ok := in.axCompletedSolve(inv, parent)
	if !ok || solve.capture.Terminal.Status != "sat" {
		return nil, nil
	}
	observationPin := output(run, "target-replay")
	candidatePin, worldPin := input(run, "model-world-candidate"), input(run, "world")
	fail := axTargetCheck("counterexample-replay", "rejected", "counterexample-invalid", run.Obligation, observationPin)
	candidateRaw, a := in.artifact(inv, candidatePin, "axiom-p4-model-world-candidate", "0.1")
	worldRaw, b := in.artifact(inv, worldPin, "axiom-p4-world", "0.1")
	observationRaw, c := in.artifact(inv, observationPin, "axiom-p4-target-replay-observation", "0.1")
	var observation struct {
		Format, Version, Profile               string
		Rule                                   string `json:"rule_digest"`
		World                                  string `json:"world_raw_digest"`
		Binding, Source, Limits, Result, Usage json.RawMessage
	}
	var candidate struct {
		Format, Version, Request, Response string
		World                              json.RawMessage
		TextClasses                        json.RawMessage `json:"text_classes"`
	}
	var source replaySourceV02
	if a != nil || b != nil || c != nil || decodeCanonical(observationRaw, &observation) != nil ||
		decodeCanonical(candidateRaw, &candidate) != nil || decodeCanonical(in.Blobs[inv.artifacts[run.Provenance].ContentDigest], &source) != nil {
		return &fail, nil
	}
	if observation.Profile != "axiom-p4-map-filter-replay-v0.1" || run.Rule != axReplayRules {
		return nil, nil
	}
	request := solve.request

	// Compare the entire bindings, including the P2 and original query identity.
	expectedBinding := map[string]string{"ir_artifact": doc.ContentDigest.String(), "ir_document_digest": doc.DomainDigest.String(),
		"obligation_set_artifact": request.Binding.ObligationSet, "obligation": run.Obligation, "semantics_digest": request.Binding.Semantics}
	var bindingFields map[string]string
	if json.Unmarshal(observation.Binding, &bindingFields) != nil {
		return &fail, nil
	}
	generator := bindingFields["generator"]
	if _, err := in.artifact(inv, generator, "generator-source", "0.1"); err != nil {
		return &fail, nil
	}
	expectedBinding["generator"] = generator
	response := output(parent, "response")
	expectedSource := map[string]string{"kind": "model-candidate", "candidate": candidatePin, "query": request.Query.RawDigest,
		"query_generator": request.Binding.Generator, "query_profile": request.Query.EncodingProfile, "request": entry.Request, "response": response}
	if len(run.Inputs) != 6 || observation.Format != "axiom-p4-target-replay-observation" || observation.Version != "0.1" ||
		observation.Rule != run.Rule || observation.World != worldPin || !matchesV02(observation.Binding, expectedBinding) ||
		!matchesV02(observation.Source, expectedSource) || candidate.Format != "axiom-p4-model-world-candidate" ||
		candidate.Version != "0.1" || candidate.Request != entry.Request || candidate.Response != response ||
		!bytes.Equal(worldRaw, candidate.World) || !axReplayBudget(observation.Limits, observation.Usage, run.Limits) {
		return &fail, nil
	}
	// This check decides the obligation over the bound concrete world.
	// The independent model-to-world comparison is reported separately.
	if !bytes.HasPrefix(solve.stdout, []byte("sat\n")) {
		return nil, nil
	}
	incomplete := axTargetCheck("state-support", "incomplete", "source-unavailable", run.Obligation, observationPin, worldPin)
	limits := requestEnvelopeLimits
	limits.Counter = ledger
	world, err := doc.DecodeAXTableWorld(worldRaw, limits)
	if err != nil {
		if code, _ := rejection.CodeOf(err); code == rejection.ResourceLimit {
			return &incomplete, nil
		}
		return &fail, nil
	}
	steps, _ := in.Request.Limit("semantic-steps")
	memory, _ := in.Request.Limit("working-memory")
	replay, err := doc.ReplayAXTable(target, world, axiomir.ExecutionLimits{MaxLogicalBytes: memory, MaxSemanticSteps: steps,
		Ledger: ledger, Owner: "v0.2-ax-replay"})
	if err != nil {
		return &incomplete, nil
	}
	if replay.Outcome != source.Terminal.Outcome {
		return &fail, nil
	}
	// WF has been checked, but the exact diagnostic fields are outside this
	// slice. A claimed target result for such a world has already failed above.
	if replay.Outcome == "input-rejected" {
		var reported struct{ Kind string }
		if json.Unmarshal(observation.Result, &reported) != nil || reported.Kind != replay.Outcome {
			return &fail, nil
		}
		return &incomplete, nil
	}
	expected, err := encodeV02WithLimits(replay.Detail, limits)
	if err != nil {
		return &incomplete, nil
	}
	if !bytes.Equal(observation.Result, expected) {
		return &fail, nil
	}
	var violation *axViolation
	if replay.Outcome == "target-violated" {
		var result struct{ Witness json.RawMessage }
		if err := json.Unmarshal(expected, &result); err != nil || result.Witness == nil {
			return &incomplete, nil
		}
		violation = &axViolation{entry.Execution, observationPin, worldRaw, result.Witness}
	}
	check := axTargetCheck("counterexample-replay", "passed", "verification-checked", run.Obligation, observationPin, worldPin)
	return &check, violation
}

var irReplayLimits = map[string][2]string{
	"ir-input-bytes": {"max_input_bytes", "byte"},
	"ir-nesting":     {"max_nesting", "level"},
	"ir-values":      {"max_values", "value"},
}

func axReplayBudget(limits, usage []byte, execution []limitV02) bool {
	var observedLimits map[string]json.RawMessage
	var used map[string]string
	if json.Unmarshal(limits, &observedLimits) != nil || json.Unmarshal(usage, &used) != nil ||
		len(observedLimits) != len(replayUnits)+1 || len(used) != len(replayUnits) {
		return false
	}
	expected := make(map[string]any, len(replayUnits)+1)
	ir := map[string]string{}
	for _, limit := range execution {
		if replayUnits[limit.Name] == limit.Unit && limit.Unit != "" {
			key := strings.ReplaceAll(limit.Name, "-", "_")
			amount := used[key]
			if _, duplicate := expected[key]; duplicate || !canonicalUint(amount) || !canonicalUint(limit.Value) ||
				len(amount) > len(limit.Value) || len(amount) == len(limit.Value) && amount > limit.Value {
				return false
			}
			expected[key] = limit.Value
			continue
		}
		name, ok := irReplayLimits[limit.Name]
		if !ok || limit.Unit != name[1] || ir[name[0]] != "" || !canonicalUint(limit.Value) {
			return false
		}
		ir[name[0]] = limit.Value
	}
	expected["ir_json"] = ir
	return len(ir) == 3 && len(expected) == len(observedLimits) && matchesV02(limits, expected)
}

func matchesAXFailure(raw []byte, doc axiomir.Document, inv evidenceInventory, target string, violation axViolation) bool {
	var row struct {
		Kind, Execution string
		Assumptions     []string
		Counterexample  struct {
			Kind                                string
			Minimality, Observed, Worlds, Trace json.RawMessage
			Preconditions                       []string
		}
	}
	if decodeStructure(raw, &row) != nil || row.Kind != "failed" || row.Execution != violation.execution ||
		row.Counterexample.Kind != "target-replay" {
		return false
	}
	c := row.Counterexample
	if !matchesV02(c.Minimality, map[string]string{"kind": "unreduced"}) {
		return false
	}
	replay := inv.executions[violation.execution]
	runOrdinal, _ := strconv.Atoi(replay.Ordinal)
	if runOrdinal < 1 {
		return false
	}
	expectedTrust := make([]string, 0, 2)
	for id, trust := range inv.trustRows {
		if trust.Category == "host-runtime" && trust.Scope.Kind == "execution" &&
			(trust.Scope.Ref == violation.execution || trust.Scope.Ref == inv.ordered[runOrdinal-1]) &&
			trust.Claim == hostTrustClaim && len(trust.Mitigations) == 0 {
			expectedTrust = append(expectedTrust, id)
		}
	}
	slices.Sort(expectedTrust)
	pre := make([]string, 0)
	for _, id := range doc.AssumeContractIDs() {
		pre = append(pre, id.String())
	}
	return bytes.Equal(c.Observed, violation.witness) && matchesV02(c.Worlds, []json.RawMessage{violation.world}) &&
		slices.Equal(c.Preconditions, pre) && slices.Equal(row.Assumptions, expectedTrust) &&
		matchesV02(c.Trace, []map[string]string{{"kind": "obligation", "ref": target},
			{"kind": "replay-observation", "artifact": violation.observation}})
}

func axTargetCheck(kind, outcome, code, obligation string, artifacts ...string) V02SemanticCheck {
	target, _ := protocol.ParseDigest(obligation)
	check := V02SemanticCheck{Kind: kind, Outcome: outcome, Code: code, Obligations: []protocol.Digest{target}}
	for _, value := range artifacts {
		pin, err := protocol.ParseDigest(value)
		if err == nil {
			check.Artifacts = append(check.Artifacts, pin)
		}
	}
	return check
}
