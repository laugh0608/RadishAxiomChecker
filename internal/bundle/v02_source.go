package bundle

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

const solveMode = "p4-solver-response-v0.2"
const replayMode = "p4-target-replay-v0.1"
const backendContractV02 = "sha256:82b1554a842fec6bef7e19be6f5a5618e6cf7271d0bfa8ec6fc70d87c3300a1e"

type limitV02 struct{ Name, Unit, Value string }
type diagnosticReferenceV02 struct {
	Kind     string
	Artifact string `json:"artifact,omitempty"`
	Ref      string `json:"ref,omitempty"`
}
type batchV02 struct {
	Format, Version, Scope, Contract, Subject string
	ObligationSet                             string `json:"obligation_set"`
	ProofPolicy                               string `json:"proof_policy"`
	Executions                                []batchEntryV02
}
type batchEntryV02 struct {
	Execution, Invocation, Provenance, Request string
	Upstream                                   upstreamV02
}
type upstreamV02 struct {
	Kind      string
	Execution string `json:"execution,omitempty"`
}

type solveSourceV02 struct {
	Format, Version, Scope, Invocation, Observation, Request string
	Launch                                                   map[string]string
	ProofPolicy                                              string `json:"proof_policy"`
	Stdout, Stderr                                           streamReferenceV02
	Terminal                                                 terminalV02
}
type replaySourceV02 struct {
	Format, Version, Scope, Invocation, Observation string
	Solve                                           string `json:"solve_execution"`
	Terminal                                        terminalV02
}

func (in V02Inspection) verifyBatch(inv evidenceInventory, ids []string) ([]protocol.Digest, error) {
	source := in.Request.Source
	if source.Contract.String() != backendContractV02 {
		return nil, sourceMismatch("backend contract is outside this candidate")
	}
	raw, present := in.Blobs[source.Batch]
	if !present {
		return nil, nil
	}
	var batch batchV02
	if err := decodeCanonical(raw, &batch); err != nil {
		return nil, err
	}
	if batch.Format != "axiom-evidence-backend-batch" || batch.Version != "0.2" || batch.Scope != "simulation" ||
		batch.Contract != source.Contract.String() || inv.subject.Kind != "axiom-ir" || batch.Subject != inv.subject.Document ||
		len(batch.Executions) != len(ids) || (batch.ProofPolicy != "attestation-allowed" && batch.ProofPolicy != "certificate-required") {
		return nil, sourceMismatch("batch header or complete execution inventory differs")
	}
	if _, err := in.artifact(inv, batch.ObligationSet, "axiom-obligation-set", "0.2"); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	solveRecords := map[string]bool{}
	var interruptions []protocol.Digest
	var solveStatus string
	for i, row := range batch.Executions {
		id := ids[i]
		run := inv.executions[id]
		if row.Execution != id || row.Provenance != run.Provenance || row.Request != input(run, "request") ||
			input(run, "canonical-ir") != inv.subject.IR || input(run, "obligation-set") != batch.ObligationSet {
			return nil, sourceMismatch("batch entry differs from Evidence execution")
		}
		if _, err := protocol.ParseDigest(row.Invocation); err != nil || seen[row.Invocation] {
			return nil, sourceMismatch("invalid or reused batch invocation")
		}
		seen[row.Invocation] = true
		if !inv.hostTrust[id] {
			return nil, rejection.New(rejection.InvalidStateSupport, "backend execution lacks scoped runtime trust")
		}
		if run.Mode == solveMode {
			if row.Upstream.Kind != "none" || row.Upstream.Execution != "" || solveStatus == "sat" {
				return nil, sourceMismatch("solve upstream or preceding SAT replay differs")
			}
			status, err := in.verifySolve(inv, batch, row, run, solveRecords)
			if err != nil {
				return nil, err
			}
			solveStatus = status
			continue
		}
		if i == 0 || row.Upstream.Kind != "solve" || row.Upstream.Execution != ids[i-1] {
			return nil, sourceMismatch("replay does not point to the preceding solve")
		}
		parent := inv.executions[ids[i-1]]
		if parent.Mode != solveMode || parent.Obligation != run.Obligation || input(parent, "request") != row.Request ||
			output(parent, "response") == "" || output(parent, "response") != input(run, "response") ||
			(solveStatus != "" && solveStatus != "sat") {
			return nil, sourceMismatch("replay parent target, request, SAT status or response differs")
		}
		solveStatus = ""
		pin, err := in.verifyReplay(inv, row, run)
		if err != nil {
			return nil, err
		}
		if pin != nil {
			interruptions = append(interruptions, *pin)
		}
	}
	if solveStatus == "sat" {
		return nil, sourceMismatch("SAT solve has no replay entry")
	}
	return interruptions, nil
}

func input(run executionV02, role string) string {
	for _, ref := range run.Inputs {
		if ref.Role == role {
			return ref.Artifact
		}
	}
	return ""
}
func output(run executionV02, role string) string {
	for _, ref := range run.Outputs {
		if ref.Role == role {
			return ref.Artifact
		}
	}
	return ""
}

func (in V02Inspection) artifact(inv evidenceInventory, pin, format, version string) ([]byte, error) {
	a, ok := inv.artifacts[pin]
	if !ok || a.Format != format || a.FormatVersion != version {
		return nil, sourceMismatch("missing declaration or wrong format for a source artifact")
	}
	return in.Blobs[a.ContentDigest], nil
}

// Captures and observations each name one invocation. Two distinct calls
// cannot share either pin, even if the record is missing. Request and stream
// bytes carry no such constraint and are checked separately for every use.
func (in V02Inspection) solveRecord(inv evidenceInventory, seen map[string]bool, pin, format string) ([]byte, error) {
	raw, err := in.artifact(inv, pin, format, "0.1")
	if err != nil {
		return nil, err
	}
	if seen[pin] {
		return nil, sourceMismatch("solve capture or observation reused across invocations")
	}
	seen[pin] = true
	return raw, nil
}

func (in V02Inspection) verifySolve(inv evidenceInventory, batch batchV02, row batchEntryV02, run executionV02, records map[string]bool) (string, error) {
	for role, version := range map[string][2]string{
		"query":   {"axiom-smtlib2-qf-uflia-query0.3", "0.3"},
		"request": {"axiom-p4-solver-request", "0.2"}, "symbols": {"axiom-p4-query-symbols", "0.1"},
		"layout": {"axiom-p4-input-layout", "0.1"},
	} {
		if _, err := in.artifact(inv, input(run, role), version[0], version[1]); err != nil {
			return "", err
		}
	}
	if len(run.Inputs) != 6 {
		return "", sourceMismatch("wrong solve input roles")
	}
	request, err := in.verifySolverRequest(inv, batch, row, run)
	if err != nil {
		return "", err
	}
	if run.Result.Kind == "interrupted" && len(run.Outputs) != 0 {
		return "", sourceMismatch("interrupted solve has execution outputs")
	}
	raw, err := in.solveRecord(inv, records, row.Provenance, "axiom-evidence-backend-capture")
	if err != nil {
		return "", err
	}
	if raw == nil {
		// The execution still binds a completed response, but without
		// the capture neither its stream ownership nor status is known.
		if run.Result.Kind == "completed" {
			return "", in.verifySolveResponse(inv, run, row.Request, nil)
		}
		return "", nil
	}
	var capture solveSourceV02
	if err := decodeCanonical(raw, &capture); err != nil {
		return "", err
	}
	if capture.Format != "axiom-evidence-backend-capture" || capture.Version != "0.1" || capture.Scope != "simulation" ||
		capture.Invocation != row.Invocation || capture.Request != row.Request || capture.ProofPolicy != batch.ProofPolicy ||
		capture.Terminal.Kind != run.Result.Kind || capture.Terminal.Code != run.Result.Code {
		return "", sourceMismatch("solve capture differs from pinned batch or execution")
	}
	for role, format := range map[string]string{
		"acceptance": "tool-acceptance", "archive": "tool-archive", "cli": "tool-executable", "dependencies": "tool-dependencies",
		"host": "host-qualification", "policy": "execution-policy", "qualification": "tool-qualification", "supervisor": "tool-executable",
	} {
		if _, err := in.artifact(inv, capture.Launch[role], format, "0.1"); err != nil {
			return "", err
		}
	}
	if len(capture.Launch) != 8 {
		return "", sourceMismatch("wrong launch members")
	}
	// The execution selects the CLI without the P4 request. Only the
	// request binds the archive and acceptance to this particular solve.
	if inv.tools[run.Tool].Artifact != capture.Launch["cli"] ||
		(request != nil && !request.matchesLaunchMaterials(capture.Launch)) {
		return "", sourceMismatch("launch differs from execution tool or solver request")
	}
	if err := in.checkStream(inv, capture.Stdout, solveStdoutLimit, capture.Terminal.Code == "stdout-limit"); err != nil {
		return "", err
	}
	if err := in.checkStream(inv, capture.Stderr, solveStderrLimit, capture.Terminal.Code == "stderr-limit"); err != nil {
		return "", err
	}
	raw, err = in.solveRecord(inv, records, capture.Observation, "axiom-evidence-capture-observation")
	if err != nil {
		return "", err
	}
	if raw != nil {
		var observation solveObservationV02
		if err := decodeCanonical(raw, &observation); err != nil {
			return "", err
		}
		if observation.Format != "axiom-evidence-capture-observation" || observation.Version != "0.1" ||
			observation.Scope != "simulation" || observation.Invocation != row.Invocation || observation.Request != row.Request ||
			!observation.Stdout.matches(capture.Stdout) || !observation.Stderr.matches(capture.Stderr) || !observation.Scheduled {
			return "", sourceMismatch("capture observation differs from source")
		}
		if _, err := in.artifact(inv, observation.Source, "captured-source", "0.1"); err != nil {
			return "", err
		}
		if err := in.verifyObservedStdin(inv, input(run, "query"), capture.Terminal, observation); err != nil {
			return "", err
		}
		if !observation.validEvents(inv, capture.Terminal) {
			return "", rejection.New(rejection.InvalidStateSupport, "capture event order or interruption cause differs")
		}
	}
	switch capture.Terminal.Kind {
	case "completed":
		status := capture.Terminal.Status
		if !slices.Contains([]string{"sat", "unsat", "unknown"}, status) || capture.Terminal.Code != "" ||
			capture.Stdout.Kind != "complete" || capture.Stderr.Kind != "complete" {
			return "", sourceMismatch("invalid completed solve terminal")
		}
		if err := in.verifySolveResponse(inv, run, row.Request, &capture); err != nil {
			return "", err
		}
		return status, nil
	case "interrupted":
		if capture.Terminal.Code == "" || capture.Terminal.Status != "" {
			return "", sourceMismatch("invalid interrupted solve terminal")
		}
		return "interrupted", nil
	default:
		return "", sourceMismatch("unknown solve terminal")
	}
}

type responseStreamV02 struct {
	Length   string `json:"byte_length"`
	Complete bool
	Digest   string `json:"raw_digest"`
}

// The inventory has already matched each descriptor to the manifest. Compare
// its canonical decimal length even if the raw stream was not delivered.
func (s responseStreamV02) matchesDescriptor(inv evidenceInventory, limit uint64) bool {
	desc, ok := inv.artifacts[s.Digest]
	return ok && s.Complete && desc.Format == "raw-stream" && desc.FormatVersion == "0.1" &&
		desc.ByteLength <= limit && s.Length == strconv.FormatUint(desc.ByteLength, 10)
}

func (in V02Inspection) verifySolveResponse(inv evidenceInventory, run executionV02, request string, capture *solveSourceV02) error {
	if len(run.Outputs) != 1 {
		return sourceMismatch("wrong completed solve outputs")
	}
	raw, err := in.artifact(inv, output(run, "response"), "axiom-p4-solver-response-observation", "0.1")
	if err != nil || raw == nil {
		return err
	}
	var response struct {
		Format, Version, Request string
		OuterTermination         string `json:"outer_termination"`
		Exit                     json.RawMessage
		Stdout, Stderr           responseStreamV02
	}
	if err := decodeCanonical(raw, &response); err != nil {
		return err
	}
	if response.Format != "axiom-p4-solver-response-observation" || response.Version != "0.1" ||
		response.Request != request || response.OuterTermination != "none" ||
		!response.Stdout.matchesDescriptor(inv, solveStdoutLimit) || !response.Stderr.matchesDescriptor(inv, solveStderrLimit) {
		return sourceMismatch("response input or stream descriptor differs")
	}
	if capture != nil && (response.Stdout.Digest != capture.Stdout.pin() || response.Stderr.Digest != capture.Stderr.pin()) {
		return sourceMismatch("response differs from captured streams")
	}
	return nil
}

type solverRequestV02 struct {
	Adapter, Limits, Tool json.RawMessage
	Binding               struct {
		Generator     string `json:"generator_source"`
		IR            string `json:"ir_artifact"`
		Document      string `json:"ir_document_digest"`
		Obligation    string
		ObligationSet string `json:"obligation_set_artifact"`
		Semantics     string `json:"semantics_digest"`
	}
	Format, Layout, Profile, Symbols, Version string
	Rules                                     string `json:"protocol_rules"`
	Query                                     struct {
		ArtifactType    string `json:"artifact_type"`
		ByteLength      string `json:"byte_length"`
		Dialect         string
		EncodingProfile string `json:"encoding_profile"`
		Rules           string `json:"query_rules"`
		RawDigest       string `json:"raw_digest"`
	}
}

func (request *solverRequestV02) matchesLaunchMaterials(launch map[string]string) bool {
	var tool struct {
		Acceptance              string `json:"acceptance_record_digest"`
		Payload                 string `json:"payload_digest"`
		Name, Version, Platform string
	}
	return decodeStructure(request.Tool, &tool) == nil &&
		tool.Acceptance == launch["acceptance"] && tool.Payload == launch["archive"]
}

// An absent request has no launch identities to compare. The inventory
// retains the missing digest and prevents semantic acceptance.
func (in V02Inspection) verifySolverRequest(inv evidenceInventory, batch batchV02, row batchEntryV02, run executionV02) (*solverRequestV02, error) {
	raw, err := in.artifact(inv, row.Request, "axiom-p4-solver-request", "0.2")
	if err != nil || raw == nil {
		return nil, err
	}
	var request solverRequestV02
	if err := decodeCanonical(raw, &request); err != nil {
		return nil, err
	}
	binding := request.Binding
	if request.Format != "axiom-p4-solver-request" || request.Version != "0.2" ||
		binding.IR != inv.subject.IR || binding.Document != inv.subject.Document || binding.Obligation != run.Obligation ||
		binding.ObligationSet != batch.ObligationSet || request.Query.RawDigest != input(run, "query") ||
		request.Query.ByteLength != strconv.FormatUint(inv.artifacts[input(run, "query")].ByteLength, 10) ||
		request.Query.ArtifactType != "axiom-smtlib2-qf-uflia-query0.3" ||
		request.Layout != input(run, "layout") || request.Symbols != input(run, "symbols") {
		return nil, sourceMismatch("solver request differs from target, IR, query or execution inputs")
	}
	if run.Rule == axSolverRules && !axBoundSolveLimits(request.Limits, run.Limits) {
		return nil, sourceMismatch("solver request limits differ from execution limits")
	}

	if _, err := in.artifact(inv, binding.Generator, "generator-source", "0.1"); err != nil {
		return nil, err
	}
	if _, err := in.artifact(inv, request.Query.Rules, "evidence-rule", "0.1"); err != nil {
		return nil, err
	}
	return &request, nil
}

func axBoundSolveLimits(raw []byte, limits []limitV02) bool {
	var request struct {
		Outer struct {
			Stdin  string `json:"stdin_bytes"`
			Stdout string `json:"stdout_bytes"`
			Stderr string `json:"stderr_bytes"`
			Wall   string `json:"wall_clock_ms"`
			Memory string `json:"working_memory_bytes"`
		} `json:"process_outer"`
		Tool struct {
			Steps string `json:"semantic_steps"`
			Wall  string `json:"wall_clock_ms"`
		} `json:"tool_internal"`
	}
	if json.Unmarshal(raw, &request) != nil || !axCanonicalLimits(raw) {
		return false
	}
	want := []limitV02{
		{"internal-semantic-steps", "step", request.Tool.Steps},
		{"internal-wall-clock", "millisecond", request.Tool.Wall},
		{"outer-stderr", "byte", request.Outer.Stderr},
		{"outer-stdin", "byte", request.Outer.Stdin},
		{"outer-stdout", "byte", request.Outer.Stdout},
		{"outer-wall-clock", "millisecond", request.Outer.Wall},
		{"outer-working-memory", "byte", request.Outer.Memory},
	}
	for _, limit := range want {
		if !canonicalUint(limit.Value) {
			return false
		}
	}
	return slices.Equal(want, limits)
}

const (
	solveStdoutLimit = 4 << 20
	solveStderrLimit = 64 << 10
)

// A missing observation leaves the actual read count unknown. The capture
// alone still binds the primary failure and the retained stream descriptors.
func (in V02Inspection) checkStream(inv evidenceInventory, stream streamReferenceV02, limit uint64, primaryLimit bool) error {
	var retained uint64
	switch stream.Kind {
	case "absent":
		if stream.Artifact != nil {
			return sourceMismatch("absent stream has an artifact")
		}
	case "complete", "prefix":
		if _, err := in.artifact(inv, stream.pin(), "raw-stream", "0.1"); err != nil {
			return err
		}
		retained = inv.artifacts[stream.pin()].ByteLength
	default:
		return sourceMismatch("invalid stream reference")
	}
	if retained > limit || (primaryLimit && (stream.Kind != "prefix" || retained != limit)) {
		return rejection.New(rejection.InvalidStateSupport, "stream declaration differs from output limit")
	}
	return nil
}

func (in V02Inspection) verifyReplay(inv evidenceInventory, row batchEntryV02, run executionV02) (*protocol.Digest, error) {
	raw, err := in.artifact(inv, row.Provenance, "axiom-evidence-backend-replay-source", "0.1")
	if err != nil || raw == nil {
		return nil, err
	}
	var source replaySourceV02
	if err := decodeCanonical(raw, &source); err != nil {
		return nil, err
	}
	if source.Format != "axiom-evidence-backend-replay-source" || source.Version != "0.1" || source.Scope != "simulation" ||
		source.Invocation != row.Invocation || source.Solve != row.Upstream.Execution ||
		source.Terminal.Kind != run.Result.Kind || source.Terminal.Code != run.Result.Code {
		return nil, sourceMismatch("replay source differs from batch or execution")
	}
	if source.Terminal.Kind == "completed" {
		if len(run.Outputs) != 1 || output(run, "target-replay") != source.Observation ||
			!slices.Contains([]string{"input-rejected", "pre-rejected", "target-not-violated", "target-violated"}, source.Terminal.Outcome) {
			return nil, sourceMismatch("invalid completed replay terminal")
		}
		_, err := in.artifact(inv, source.Observation, "axiom-p4-target-replay-observation", "0.1")
		return nil, err
	}
	if source.Terminal.Kind != "interrupted" || source.Terminal.Outcome != "" || len(run.Outputs) != 0 {
		return nil, sourceMismatch("invalid interrupted replay terminal")
	}
	raw, err = in.artifact(inv, source.Observation, "axiom-evidence-replay-interruption", "0.2")
	if err != nil || raw == nil {
		return nil, err
	}
	if err := in.verifyInterruption(inv, source, row, run, raw); err != nil {
		return nil, err
	}
	pin, err := protocol.ParseDigest(source.Observation)
	return &pin, err
}

type interruptionV02 struct {
	Format, Version, Scope, Generator, Request, Stage, Code string
	Solve                                                   string `json:"solve_execution"`
	Policy                                                  string `json:"component_policy"`
	Cause                                                   causeV02
	Diagnostic                                              diagnosticReferenceV02
}

type causeV02 struct {
	Kind     string
	Resource string `json:"resource,omitempty"`
	Limit    string `json:"limit,omitempty"`
	Artifact string `json:"artifact,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Feature  string `json:"feature,omitempty"`
}

func (in V02Inspection) verifyInterruption(inv evidenceInventory, source replaySourceV02, row batchEntryV02, run executionV02, raw []byte) error {
	var record interruptionV02
	if err := decodeCanonical(raw, &record); err != nil {
		return err
	}
	if record.Format != "axiom-evidence-replay-interruption" || record.Version != "0.2" || record.Scope != "simulation" ||
		record.Request != row.Request || record.Solve != source.Solve || record.Code != source.Terminal.Code {
		return sourceMismatch("structured interruption differs from bound replay")
	}
	if _, err := in.artifact(inv, record.Generator, "generator-source", "0.1"); err != nil {
		return err
	}
	switch record.Diagnostic.Kind {
	case "absent":
		if record.Diagnostic.Ref != "" {
			return sourceMismatch("absent diagnostic has a reference")
		}
	case "artifact":
		if _, err := in.artifact(inv, record.Diagnostic.Ref, "component-diagnostic-text", "0.1"); err != nil {
			return err
		}
	default:
		return sourceMismatch("unknown interruption diagnostic")
	}
	roles := []string{"canonical-ir", "obligation-set", "request", "response"}
	expectedInput := input(run, "response")
	if record.Stage == "replay" {
		roles = append(roles, "model-world-candidate", "world")
		expectedInput = input(run, "world")
		if _, err := in.artifact(inv, expectedInput, "axiom-p4-world", "0.1"); err != nil {
			return err
		}
		if _, err := in.artifact(inv, input(run, "model-world-candidate"), "axiom-p4-model-world-candidate", "0.1"); err != nil {
			return err
		}
	} else if record.Stage != "model" {
		return sourceMismatch("unknown interruption stage")
	}
	if len(run.Inputs) != len(roles) {
		return sourceMismatch("wrong interruption input roles")
	}
	for _, role := range roles {
		if input(run, role) == "" {
			return sourceMismatch("missing interruption input role")
		}
	}
	inputCode := "model-decode"
	inputReasons := []string{"binding-mismatch", "invalid-model"}
	if record.Stage == "replay" {
		inputCode = "replay-error"
		inputReasons = []string{"binding-mismatch", "invalid-world", "noncanonical-world"}
	}
	switch record.Cause.Kind {
	case "input-error":
		if record.Code != inputCode || record.Cause.Artifact != expectedInput || !slices.Contains(inputReasons, record.Cause.Reason) {
			return sourceMismatch("interruption input cause differs from stage and role")
		}
	case "resource-limit":
		if record.Code != "component-limit" {
			return sourceMismatch("resource cause has wrong code")
		}
	case "unsupported":
		if record.Stage != "replay" || record.Code != "unsupported" ||
			!slices.Contains([]string{"ir-version", "obligation-kind", "profile", "semantic-feature"}, record.Cause.Feature) {
			return sourceMismatch("unsupported cause has wrong stage, code or feature")
		}
	case "component-error":
		if record.Code != inputCode {
			return sourceMismatch("component error has wrong code")
		}
	default:
		return sourceMismatch("unknown interruption cause")
	}
	return in.verifyComponentPolicy(inv, record, run)
}

var modelUnits = map[string]string{
	"candidate-bytes": "byte", "decode-steps": "step", "integer-digits": "digit", "text-bytes": "byte", "value-cells": "cell", "world-bytes": "byte",
}
var replayUnits = map[string]string{
	"comparisons": "comparison", "digit-work": "digit", "evaluation-steps": "step", "integer-digits": "digit", "output-bytes": "byte",
	"path-bytes": "byte", "rows": "row", "text-bytes": "byte", "type-items": "item", "value-cells": "cell", "world-bytes": "byte", "world-depth": "level", "world-nodes": "node",
}

func (in V02Inspection) verifyComponentPolicy(inv evidenceInventory, record interruptionV02, run executionV02) error {
	raw, err := in.artifact(inv, record.Policy, "axiom-evidence-component-policy", "0.1")
	if err != nil || raw == nil {
		return err
	}
	var policy struct {
		Format, Version, Stage string
		Limits                 []limitV02
	}
	if err := decodeCanonical(raw, &policy); err != nil {
		return err
	}
	units := replayUnits
	limits := map[string]limitV02{}
	if record.Stage == "model" {
		units = modelUnits
		if requestRaw, err := in.artifact(inv, record.Request, "axiom-p4-solver-request", "0.2"); err != nil {
			return err
		} else if requestRaw != nil {
			var outer struct {
				Limits struct{ Component map[string]json.RawMessage }
			}
			// This projection only reads the six registered component limits.
			var root, scoped map[string]json.RawMessage
			if _, err := strictjson.ParseCanonical(requestRaw, requestEnvelopeLimits); err != nil {
				return err
			}
			if json.Unmarshal(requestRaw, &root) != nil || json.Unmarshal(root["limits"], &scoped) != nil ||
				json.Unmarshal(scoped["component"], &outer.Limits.Component) != nil {
				return sourceMismatch("invalid model request limits")
			}
			for name, unit := range units {
				var value string
				if err := json.Unmarshal(outer.Limits.Component[strings.ReplaceAll(name, "-", "_")], &value); err != nil {
					return sourceMismatch("missing model request limit")
				}
				limits[name] = limitV02{name, unit, value}
			}
		}
	} else {
		for _, limit := range run.Limits {
			if _, ok := units[limit.Name]; !ok {
				continue
			}
			if _, exists := limits[limit.Name]; exists {
				return sourceMismatch("duplicate production replay limit")
			}
			limits[limit.Name] = limit
		}
	}
	if policy.Format != "axiom-evidence-component-policy" || policy.Version != "0.1" || policy.Stage != record.Stage ||
		len(policy.Limits) != len(units) {
		return sourceMismatch("component policy header or inventory differs")
	}
	prev := ""
	causeFound := false
	for _, limit := range policy.Limits {
		if limit.Name <= prev || units[limit.Name] != limit.Unit || !canonicalUint(limit.Value) ||
			(len(limits) != 0 && limits[limit.Name] != limit) {
			return sourceMismatch("component policy differs from production budget")
		}
		prev = limit.Name
		if limit.Name == record.Cause.Resource && limit.Value == record.Cause.Limit {
			causeFound = true
		}
	}
	if record.Cause.Kind == "resource-limit" && !causeFound {
		return sourceMismatch("claimed exhausted limit differs from production budget")
	}
	return nil
}

func canonicalUint(value string) bool {
	return value != "" && (len(value) == 1 || value[0] != '0') &&
		strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) == -1
}
