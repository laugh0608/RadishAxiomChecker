package bundle

import (
	"bytes"
	"encoding/json"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

// V02SemanticCheck reports a scoped comparison, not an Evidence conclusion.
type V02SemanticCheck struct {
	Kind, Outcome, Code           string
	Artifacts, Obligations, Trust []protocol.Digest
}

// VerifyAXTable checks the supported IR, its exact P2 inventory, and supported
// completed replays. The caller first verifies the complete exchange and source.
func (in V02Inspection) VerifyAXTable(ledger *resourcebudget.Ledger) ([]V02SemanticCheck, []protocol.Digest) {
	inv, err := in.inventory()
	if err != nil || inv.subject.Kind != "axiom-ir" || !in.Request.Source.Backend {
		return nil, nil
	}
	artifactID, _ := protocol.ParseDigest(inv.subject.IR)
	subjectCheck := V02SemanticCheck{Kind: "subject", Outcome: "passed", Code: "verification-checked", Artifacts: []protocol.Digest{artifactID}}
	raw, err := in.artifact(inv, inv.subject.IR, "axiom-ir", "0.2")
	if err != nil {
		subjectCheck.Outcome, subjectCheck.Code = "rejected", "subject-mismatch"
		return []V02SemanticCheck{subjectCheck}, nil
	}
	limits := requestEnvelopeLimits
	limits.Counter = ledger
	doc, err := axiomir.ParseAXTableV02(raw, limits)
	if err != nil {
		// Some valid v0.2 terms have types or canonical forms outside the
		// retained structural parser. Reject definite wire errors only.
		code, _ := rejection.CodeOf(err)
		switch code {
		case rejection.InvalidUTF8, rejection.NoncanonicalJSON, rejection.NoncanonicalOrder,
			rejection.DuplicateMember, rejection.JSONNumberOrNull, rejection.DigestMismatch,
			rejection.MissingRequiredMember, rejection.UnknownMember:
			subjectCheck.Outcome, subjectCheck.Code = "rejected", "invalid-ir"
			return []V02SemanticCheck{subjectCheck}, nil
		default:
			return nil, nil
		}
	}
	semantics := map[string]string{"name": "keyed-finite-table-semantics", "sha256": "sha256:" + axiomir.SemanticsV02}
	if doc.DomainDigest.String() != inv.subject.Document || !matchesV02(inv.subject.Semantics, semantics) {
		subjectCheck.Outcome, subjectCheck.Code = "rejected", "subject-mismatch"
		return []V02SemanticCheck{subjectCheck}, nil
	}

	var batch batchV02
	if decodeCanonical(in.Blobs[in.Request.Source.Batch], &batch) != nil {
		return []V02SemanticCheck{subjectCheck}, nil
	}
	setID, _ := protocol.ParseDigest(batch.ObligationSet)
	targets, err := in.checkAXObligations(doc, inv, setID, semantics, limits)
	obligationCheck := V02SemanticCheck{Kind: "obligation-reconstruction", Outcome: "passed", Code: "verification-checked",
		Artifacts: []protocol.Digest{artifactID, setID}}
	if err != nil {
		if code, _ := rejection.CodeOf(err); code == rejection.ResourceLimit {
			return []V02SemanticCheck{subjectCheck}, nil
		}
		obligationCheck.Outcome, obligationCheck.Code = "rejected", "obligation-mismatch"
		return []V02SemanticCheck{subjectCheck, obligationCheck}, nil
	}
	for id := range targets {
		pin, _ := protocol.ParseDigest(id)
		obligationCheck.Obligations = append(obligationCheck.Obligations, pin)
	}
	checks := []V02SemanticCheck{subjectCheck, obligationCheck}
	checks = append(checks, in.checkAXCoreSupport(doc, inv, targets, raw, ledger)...)
	checks = append(checks, in.checkAXReplayHistory(doc, inv, batch, targets, ledger)...)
	checks = in.checkAXConclusion(inv, targets, checks, ledger)
	interruptions, resolved := in.checkAXInterruptions(doc, inv, batch, ledger)
	checks = append(checks, interruptions...)
	return append(checks, in.checkAXModels(doc, inv, batch, ledger)...), resolved
}

func (in V02Inspection) checkAXObligations(doc axiomir.Document, inv evidenceInventory, setID protocol.Digest, semantics map[string]string, limits strictjson.Limits) (map[string]axiomir.ObligationDefinition, error) {
	var set struct {
		Format      string
		Version     string `json:"format_version"`
		IR          string `json:"ir_artifact"`
		Document    string `json:"ir_document_digest"`
		IRVersion   string `json:"ir_version"`
		Semantics   json.RawMessage
		Profile     struct{ Name, Version string } `json:"obligation_profile"`
		Scope       string
		Obligations []evidenceEntryV02
	}
	raw := in.Blobs[setID]
	if _, err := strictjson.ParseCanonical(raw, limits); err != nil {
		return nil, err
	}
	mismatch := rejection.New(rejection.ObligationMismatch, "P2 or Evidence inventory differs from independent IR reconstruction")
	if decodeStructure(raw, &set) != nil ||
		set.Format != "axiom-obligation-set" || set.Version != "0.2" || set.IRVersion != "0.2" ||
		set.IR != inv.subject.IR || set.Document != inv.subject.Document || set.Scope != "ir-derived" ||
		set.Profile.Name != "keyed-finite-table-verification" || set.Profile.Version != "0.2" ||
		!matchesV02(set.Semantics, semantics) {
		return nil, mismatch
	}
	definitions := map[string][]byte{}
	targets := map[string]axiomir.ObligationDefinition{}
	for _, def := range doc.StaticObligationDefinitions() {
		subject := map[string]any{"kind": def.Subject.Kind, "ir_document_digest": set.Document}
		switch def.Subject.Kind {
		case "node", "contract", "node-path", "contract-path":
			subject["id"] = def.Subject.ID.String()
			if def.Subject.Path != nil {
				subject["path"] = def.Subject.Path
			}
		case "field":
			subject["direction"], subject["interface"], subject["name"] = def.Subject.Direction, def.Subject.Interface, def.Subject.Name
		}
		canonical := encodeV02(map[string]any{"expectation": def.Expectation, "kind": def.Kind, "subject": subject})
		if canonical == nil {
			return nil, mismatch
		}
		id := protocol.DomainDigest(evidenceDomain+"obligation", canonical).String()
		if _, duplicate := definitions[id]; duplicate {
			return nil, mismatch
		}
		definitions[id], targets[id] = canonical, def
	}
	if len(set.Obligations) != len(definitions) {
		return nil, mismatch
	}
	var previous string
	for _, row := range set.Obligations {
		if row.ID <= previous || row.Result != nil || !bytes.Equal(row.Definition, definitions[row.ID]) {
			return nil, mismatch
		}
		previous = row.ID
	}

	ev, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return nil, mismatch
	}
	for _, row := range ev.Trust {
		var trust trustV02
		if decodeStructure(row.Definition, &trust) != nil {
			return nil, mismatch
		}
		canonical := encodeV02(map[string]any{"expectation": "trust", "kind": "trust-boundary",
			"subject": map[string]string{"category": trust.Category, "kind": "trust", "scope": row.ID}})
		if canonical == nil {
			return nil, mismatch
		}
		definitions[protocol.DomainDigest(evidenceDomain+"obligation", canonical).String()] = canonical
	}
	if len(ev.Obligations) != len(definitions) {
		return nil, mismatch
	}
	for _, row := range ev.Obligations {
		if !bytes.Equal(row.Definition, definitions[row.ID]) {
			return nil, mismatch
		}
	}
	for _, run := range inv.executions {
		if run.Mode != "strict-ir-v0.2" && input(run, "obligation-set") != setID.String() {
			return nil, mismatch
		}
		switch run.Mode {
		case "strict-ir-v0.2":
			if targets[run.Obligation].Kind != "ir-structure" {
				return nil, mismatch
			}
		case "core-empty-effects-v0.1":
			if targets[run.Obligation].Kind != "effect-empty" {
				return nil, mismatch
			}
		case "core-field-origin-v0.1":
			if targets[run.Obligation].Kind != "field-origin" {
				return nil, mismatch
			}
		default:
			if targets[run.Obligation].Expectation != "prove" {
				return nil, mismatch
			}
		}
	}
	return targets, nil
}

func matchesV02(raw []byte, value any) bool {
	encoded := encodeV02(value)
	return encoded != nil && bytes.Equal(raw, encoded)
}

// Fixed ASCII member names are used for constructed values. The strict encoder
// handles Text values (including Unicode escapes inserted by encoding/json).
func encodeV02(value any) []byte {
	canonical, _ := encodeV02WithLimits(value, requestEnvelopeLimits)
	return canonical
}

func encodeV02WithLimits(value any, limits strictjson.Limits) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	tree, err := strictjson.ParseDocument(data, limits)
	if err != nil {
		return nil, err
	}
	return strictjson.CanonicalBytes(tree)
}
