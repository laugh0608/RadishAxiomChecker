package bundle

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

const evidenceDomain = "axiom-evidence-v0.2:"
const hostTrustClaim = "The scoped runtime and capture report the execution faithfully."

type evidenceEntryV02 struct {
	ID         string          `json:"id"`
	Definition json.RawMessage `json:"definition"`
	Result     json.RawMessage `json:"result,omitempty"`
}

type evidenceV02 struct {
	Artifacts []struct {
		Length  string `json:"byte_length"`
		Digest  string `json:"content_digest"`
		Format  string
		Version string `json:"format_version"`
	}
	Conclusion                                       json.RawMessage
	Algorithm                                        string `json:"digest_algorithm"`
	Version                                          string `json:"evidence_version"`
	Executions, Obligations, Tools, Trust, Uncovered []evidenceEntryV02
	Format, Producer                                 string
	Profile                                          struct{ Name, Version string } `json:"obligation_profile"`
	Subject                                          json.RawMessage
}

type subjectV02 struct {
	Kind      string
	Artifact  string          `json:"artifact,omitempty"`
	IR        string          `json:"ir_artifact,omitempty"`
	Document  string          `json:"ir_document_digest,omitempty"`
	Version   string          `json:"ir_version,omitempty"`
	Semantics json.RawMessage `json:"semantics,omitempty"`
}

type executionV02 struct {
	Kind, Mode, Obligation, Ordinal, Provenance, Rule, Tool string
	Inputs, Outputs                                         []struct{ Role, Artifact string }
	Limits                                                  []limitV02
	Result                                                  terminalV02
}

type terminalV02 struct {
	Kind    string
	Code    string `json:"code,omitempty"`
	Outcome string `json:"outcome,omitempty"`
	Status  string `json:"status,omitempty"`
}

type trustV02 struct {
	Category, Claim string
	Mitigations     []struct{ Kind, Ref string }
	Scope           struct{ Kind, Ref string }
}

type toolV02 struct {
	Artifact, Name, Version string
	Roles                   []string
}

type evidenceInventory struct {
	subject    subjectV02
	artifacts  map[string]protocol.Artifact
	executions map[string]executionV02
	ordered    []string
	trustIDs   []protocol.Digest
	hostTrust  map[string]bool
	trustRows  map[string]trustV02
	tools      map[string]toolV02
}

// EvidenceIdentity establishes the observed raw digest and supported envelope
// identity before inventory checks. Proof and replay are later slices.
func (in V02Inspection) EvidenceIdentity() (protocol.Digest, error) {
	if in.EvidenceRaw == nil {
		return protocol.Digest{}, nil
	}
	_, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return protocol.Digest{}, err
	}
	return protocol.DomainDigest(evidenceDomain+"document", in.EvidenceRaw), nil
}

func readEvidenceV02(raw []byte) (evidenceV02, error) {
	var ev evidenceV02
	if err := decodeCanonical(raw, &ev); err != nil {
		return ev, err
	}
	if ev.Format != "axiom-evidence" || ev.Version != "0.2" || ev.Algorithm != "sha-256" ||
		ev.Profile.Name != "keyed-finite-table-verification" || ev.Profile.Version != "0.2" {
		return ev, rejection.New(rejection.UnsupportedVersion, "unsupported evidence version or profile")
	}
	if ev.Artifacts == nil || ev.Executions == nil || ev.Obligations == nil || ev.Tools == nil ||
		ev.Trust == nil || ev.Uncovered == nil || ev.Subject == nil || ev.Conclusion == nil || ev.Producer == "" {
		return ev, rejection.New(rejection.MissingRequiredMember, "incomplete Evidence envelope")
	}
	return ev, nil
}

func decodeCanonical(raw []byte, out any) error {
	if _, err := strictjson.ParseCanonical(raw, requestEnvelopeLimits); err != nil {
		return err
	}
	return decodeStructure(raw, out)
}

// The strict parser establishes canonical keys and values before the standard
// decoder projects the typed fields. Re-encoding is never used for input IDs.
func decodeStructure(raw []byte, out any) error {
	if err := exactFieldNames(raw, reflect.TypeOf(out).Elem()); err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return rejection.New(rejection.InvalidJSON, "invalid exchange record")
	}
	return nil
}

// encoding/json matches keys case-insensitively. The exchange projection must
// first reject aliases, including aliases alongside a correctly spelled key.
func exactFieldNames(raw []byte, target reflect.Type) error {
	if target == reflect.TypeFor[json.RawMessage]() {
		return nil
	}
	switch target.Kind() {
	case reflect.Slice:
		var elements []json.RawMessage
		if err := json.Unmarshal(raw, &elements); err != nil {
			return rejection.New(rejection.InvalidJSON, "expected exchange array")
		}
		for _, element := range elements {
			if err := exactFieldNames(element, target.Elem()); err != nil {
				return err
			}
		}
	case reflect.Struct:
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return rejection.New(rejection.InvalidJSON, "expected exchange object")
		}
		for i := range target.NumField() {
			field := target.Field(i)
			name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" {
				name = strings.ToLower(field.Name)
			}
			value, ok := object[name]
			if !ok {
				if options == "omitempty" {
					continue
				}
				return rejection.New(rejection.MissingRequiredMember, "exchange record is missing a member")
			}
			if err := exactFieldNames(value, field.Type); err != nil {
				return err
			}
			delete(object, name)
		}
		if len(object) != 0 {
			return rejection.New(rejection.UnknownMember, "exchange record has an unknown member")
		}
	}
	return nil
}

func checkEntryIDs(kind string, entries []evidenceEntryV02) error {
	var previous string
	for _, entry := range entries {
		if entry.ID <= previous || entry.Definition == nil ||
			(entry.Result != nil) != (kind == "obligation") ||
			protocol.DomainDigest(evidenceDomain+kind, entry.Definition).String() != entry.ID {
			return rejection.New(rejection.ManifestCoverage, "invalid, unordered or mismatched Evidence entry identity")
		}
		previous = entry.ID
	}
	return nil
}

func (in V02Inspection) inventory() (evidenceInventory, error) {
	ev, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return evidenceInventory{}, err
	}
	inv := evidenceInventory{artifacts: map[string]protocol.Artifact{}, executions: map[string]executionV02{}, hostTrust: map[string]bool{}, trustRows: map[string]trustV02{}}
	if err := decodeStructure(ev.Subject, &inv.subject); err != nil {
		return inv, err
	}
	subject := inv.subject
	subjectPin := subject.Artifact
	switch subject.Kind {
	case "axiom-ir":
		subjectPin = subject.IR
		if subject.Artifact != "" || subject.Version != "0.2" || subject.Semantics == nil {
			return inv, rejection.New(rejection.ManifestCoverage, "invalid canonical subject descriptor")
		}
		if _, err := protocol.ParseDigest(subject.Document); err != nil {
			return inv, err
		}
	case "rejected-ir":
		if subject.IR != "" || subject.Version != "" || subject.Document != "" || subject.Semantics != nil {
			return inv, rejection.New(rejection.ManifestCoverage, "invalid rejected subject descriptor")
		}
	default:
		return inv, rejection.New(rejection.UnknownTag, "unknown subject kind")
	}

	described := map[string]protocol.Artifact{}
	var subjectRole string
	for _, a := range in.Manifest.Artifacts {
		if a.HasRole("evidence-artifact") {
			described[a.ContentDigest.String()] = a
		}
		if a.HasRole("subject") {
			subjectRole = a.ContentDigest.String()
		}
	}
	if subjectRole != subjectPin || len(described) != len(ev.Artifacts) {
		return inv, rejection.New(rejection.ManifestCoverage, "manifest coverage or subject differs from Evidence")
	}
	var previous string
	for _, a := range ev.Artifacts {
		desc, ok := described[a.Digest]
		if !ok || a.Digest <= previous || desc.Format != a.Format || desc.FormatVersion != a.Version ||
			strconv.FormatUint(desc.ByteLength, 10) != a.Length {
			return inv, rejection.New(rejection.ManifestCoverage, "Evidence artifact descriptor differs from manifest")
		}
		previous = a.Digest
		inv.artifacts[a.Digest] = desc
	}
	if _, ok := inv.artifacts[subjectPin]; !ok {
		return inv, rejection.New(rejection.ManifestCoverage, "subject artifact is not declared in Evidence")
	}
	for _, group := range []struct {
		kind    string
		entries []evidenceEntryV02
	}{
		{"tool", ev.Tools}, {"execution", ev.Executions}, {"obligation", ev.Obligations}, {"trust", ev.Trust}, {"uncovered", ev.Uncovered},
	} {
		if err := checkEntryIDs(group.kind, group.entries); err != nil {
			return inv, err
		}
	}

	tools := map[string]toolV02{}
	inv.tools = tools
	for _, entry := range ev.Tools {
		var tool toolV02
		if err := decodeStructure(entry.Definition, &tool); err != nil {
			return inv, err
		}
		if _, ok := inv.artifacts[tool.Artifact]; !ok || tool.Name == "" || tool.Version == "" || len(tool.Roles) == 0 {
			return inv, rejection.New(rejection.ManifestCoverage, "invalid Evidence tool binding")
		}
		tools[entry.ID] = tool
	}
	if !slices.Contains(tools[ev.Producer].Roles, "evidence-producer") {
		return inv, rejection.New(rejection.InvalidStateSupport, "Evidence producer role is absent")
	}
	obligations := map[string]bool{}
	for _, entry := range ev.Obligations {
		obligations[entry.ID] = true
	}
	inv.ordered = make([]string, len(ev.Executions))
	for _, entry := range ev.Executions {
		var run executionV02
		if err := decodeStructure(entry.Definition, &run); err != nil {
			return inv, err
		}
		index, err := strconv.ParseUint(run.Ordinal, 10, 64)
		if err != nil || index >= uint64(len(inv.ordered)) || strconv.FormatUint(index, 10) != run.Ordinal || inv.ordered[index] != "" {
			return inv, rejection.New(rejection.InvalidStateSupport, "execution ordinals are not continuous and unique")
		}
		role, kind := executionMode(run.Mode)
		if kind == "" || run.Kind != kind || !slices.Contains(tools[run.Tool].Roles, role) || !obligations[run.Obligation] {
			return inv, rejection.New(rejection.InvalidStateSupport, "execution mode, target or tool role differs")
		}
		if run.Inputs == nil || run.Outputs == nil || run.Limits == nil {
			return inv, rejection.New(rejection.MissingRequiredMember, "execution references or limits are absent")
		}
		if _, ok := inv.artifacts[run.Provenance]; !ok {
			return inv, sourceMismatch("unlisted execution provenance")
		}
		if _, ok := inv.artifacts[run.Rule]; !ok {
			return inv, sourceMismatch("unlisted execution rule")
		}
		for _, refs := range [][]struct{ Role, Artifact string }{run.Inputs, run.Outputs} {
			prev := ""
			for _, ref := range refs {
				if _, ok := inv.artifacts[ref.Artifact]; !ok || ref.Role <= prev {
					return inv, sourceMismatch("invalid execution artifact reference")
				}
				prev = ref.Role
			}
		}
		if err := checkCoreRun(run, subjectPin, subject.Kind); err != nil {
			return inv, err
		}
		inv.ordered[index] = entry.ID
		inv.executions[entry.ID] = run
	}
	for _, row := range ev.Trust {
		var trust trustV02
		if err := decodeStructure(row.Definition, &trust); err != nil {
			return inv, err
		}
		if trust.Category == "" || trust.Claim == "" || trust.Mitigations == nil {
			return inv, rejection.New(rejection.InvalidStateSupport, "invalid Evidence trust declaration")
		}
		if _, err := protocol.ParseDigest(trust.Scope.Ref); err != nil {
			return inv, err
		}
		if trust.Category == "host-runtime" && trust.Scope.Kind == "execution" &&
			trust.Claim == hostTrustClaim && len(trust.Mitigations) == 0 {
			inv.hostTrust[trust.Scope.Ref] = true
		}
		id, err := protocol.ParseDigest(row.ID)
		if err != nil {
			return inv, err
		}
		inv.trustIDs = append(inv.trustIDs, id)
		inv.trustRows[row.ID] = trust
	}
	return inv, nil
}

func executionMode(mode string) (role, kind string) {
	switch mode {
	case "strict-ir-v0.2":
		return "ir-normalizer", "normalize"
	case "core-empty-effects-v0.1", "core-field-origin-v0.1", "p4-solver-response-v0.2":
		return "prover", "prove"
	case "p4-target-replay-v0.1":
		return "counterexample-replayer", "replay-counterexample"
	default:
		return "", ""
	}
}

type V02SourceReview struct {
	Trust, Interruptions []protocol.Digest
	PolicyChecks         []V02SemanticCheck
}

func (in V02Inspection) VerifySource() (V02SourceReview, error) {
	inv, err := in.inventory()
	if err != nil {
		return V02SourceReview{}, err
	}
	review := V02SourceReview{Trust: inv.trustIDs, PolicyChecks: in.checkAXTrustPolicy(inv)}
	var backend []string
	for _, id := range inv.ordered {
		run := inv.executions[id]
		if run.Mode == solveMode || run.Mode == replayMode {
			backend = append(backend, id)
		}
	}
	if (len(backend) > 0) != in.Request.Source.Backend {
		return review, sourceMismatch("source branch differs from Evidence execution inventory")
	}
	if len(backend) == 0 {
		return review, nil
	}
	interruptions, err := in.verifyBatch(inv, backend)
	sort.Slice(interruptions, func(i, j int) bool { return interruptions[i].String() < interruptions[j].String() })
	review.Interruptions = slices.Compact(interruptions)
	return review, err
}

func (in V02Inspection) checkAXTrustPolicy(inv evidenceInventory) []V02SemanticCheck {
	var invalid, disallowed []protocol.Digest
	for _, pin := range inv.trustIDs {
		trust := inv.trustRows[pin.String()]
		if !protocol.KnownTrustCategory(trust.Category) || !axValidTrustScope(inv, trust) {
			invalid = append(invalid, pin)
		}
		if !slices.Contains(in.Request.AssurancePolicy.AllowedTrustCategories, trust.Category) {
			disallowed = append(disallowed, pin)
		}
	}
	var checks []V02SemanticCheck
	if len(invalid) != 0 {
		checks = append(checks, V02SemanticCheck{Kind: "state-support", Outcome: "rejected", Code: "invalid-state-support", Trust: invalid})
	}
	if len(disallowed) != 0 {
		checks = append(checks, V02SemanticCheck{Kind: "state-support", Outcome: "incomplete", Code: "trust-not-allowed", Trust: disallowed})
	} else if len(invalid) == 0 {
		check := V02SemanticCheck{Kind: "state-support", Outcome: "passed", Code: "state-support-checked"}
		if len(inv.trustIDs) != 0 {
			check.Outcome, check.Trust = "trusted", inv.trustIDs
		}
		checks = append(checks, check)
	}
	return checks
}

func axValidTrustScope(inv evidenceInventory, trust trustV02) bool {
	kind, ref := trust.Scope.Kind, trust.Scope.Ref
	if trust.Category == "proof-backend" {
		return kind == "tool" && slices.Contains(inv.tools[ref].Roles, "prover")
	}
	if trust.Category == "production-generator" {
		return kind == "execution" && inv.executions[ref].Mode == solveMode
	}
	switch kind {
	case "execution":
		_, ok := inv.executions[ref]
		return ok
	case "tool":
		_, ok := inv.tools[ref]
		return ok
	case "artifact":
		_, ok := inv.artifacts[ref]
		return ok
	case "ir":
		return ref == inv.subject.Document || ref == inv.subject.IR
	case "program":
		return ref == inv.subject.Document
	default:
		return false
	}
}

func sourceMismatch(detail string) error {
	return rejection.New("source-binding-mismatch", detail)
}

func checkCoreRun(run executionV02, subject, subjectKind string) error {
	var rule string
	var inputs, outputs []string
	switch run.Mode {
	case "strict-ir-v0.2":
		rule = "sha256:6d4fd0366adc15ab79ea7143b5cd656c0e3dc06df90be446c72c210e53a5480c"
		inputs, outputs = []string{"candidate"}, []string{"structure-observation"}
		if input(run, "candidate") != subject {
			return sourceMismatch("structure run differs from subject")
		}
		if subjectKind == "axiom-ir" {
			outputs = append(outputs, "canonical-ir")
		}
	case "core-empty-effects-v0.1", "core-field-origin-v0.1":
		rule = "sha256:80ec918ae8e5d952ebd7d984db452f22b65d69ebe8fa9f084150bd8d5353bb9b"
		if run.Mode == "core-field-origin-v0.1" {
			rule = "sha256:2a88689852fba4f505224d2f2043ae0382ba9a18b18e35d83b77fa1d5746878f"
		}
		inputs, outputs = []string{"canonical-ir", "generator-source", "obligation-set"}, []string{"derivation"}
		if input(run, "canonical-ir") != subject {
			return sourceMismatch("core prove run differs from subject")
		}
	default:
		return nil
	}
	if run.Rule != rule {
		return sourceMismatch("wrong core execution rule")
	}
	if run.Result.Kind != "completed" {
		outputs = nil
	}
	if len(run.Inputs) != len(inputs) || len(run.Outputs) != len(outputs) {
		return sourceMismatch("wrong core input or output inventory")
	}
	for _, role := range inputs {
		if input(run, role) == "" {
			return sourceMismatch("missing core input role")
		}
	}
	for _, role := range outputs {
		if output(run, role) == "" {
			return sourceMismatch("missing core output role")
		}
	}
	return nil
}
