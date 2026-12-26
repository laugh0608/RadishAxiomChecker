package checkresult

import (
	"crypto/sha256"
	"slices"
	"sort"
	"time"

	"radishaxiom.dev/independent-checker-go/internal/bundle"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

const reviewContractV02 = "sha256:b060d887493f3d7999ad0aeb0464e669b0bd57ef445106bafe5d2b0dc1bd9317"

// InvokeV02 reviews the simulation exchange and the supported AX-B01 checks.
// Unsupported proof and replay semantics keep the overall result incomplete.
func InvokeV02(root string, pins bundle.V02Pins, boundary IdentityBoundary, runtime RuntimeIdentity) ([]byte, error) {
	if err := ValidateRuntimeIdentity(boundary, runtime); err != nil {
		return nil, err
	}
	if pins.ReviewContract.String() != reviewContractV02 {
		return nil, rejection.New("source-binding-mismatch", "caller review contract is outside this candidate")
	}
	tcb, err := normalizeRuntimeIdentity(boundary, runtime)
	if err != nil {
		return nil, err
	}
	ledger := resourcebudget.New(time.Now)
	in, err := bundle.InspectV02(root, pins, ledger)
	if err != nil {
		return nil, err
	}

	doc := CompanionDocument{
		Checker: CompanionChecker{Artifact: runtime.CheckerArtifact, Name: checkerName,
			Source: boundary.Checker.Source, Toolchain: boundary.Checker.Toolchain, Version: boundary.Checker.Version},
		Request:          DocumentIdentity{ContentDigest: in.RequestRaw, DomainDigest: in.Request.DomainDigest, DomainAvailable: true},
		MissingArtifacts: in.Missing,
		TCB:              tcb,
	}
	addCheck := func(def CheckDefinition) {
		sort.Slice(def.Refs, func(i, j int) bool {
			if def.Refs[i].Kind != def.Refs[j].Kind {
				return def.Refs[i].Kind < def.Refs[j].Kind
			}
			return def.Refs[i].ID.String() < def.Refs[j].ID.String()
		})
		def.Refs = slices.Compact(def.Refs)
		id := protocol.DomainDigest("axiom-independent-check-v0.2:check", encodeDefinition(def))
		doc.Checks = append(doc.Checks, Check{ID: id, Definition: def})
	}
	add := func(kind CheckKind, outcome CheckOutcome, code string, pins ...protocol.Digest) {
		def := CheckDefinition{Kind: kind, Outcome: outcome, Codes: []string{code}}
		for _, pin := range pins {
			def.Refs = append(def.Refs, Ref{Kind: RefArtifact, ID: pin})
		}
		addCheck(def)
	}
	if len(in.Missing) != 0 {
		add(CheckIdentity, CheckIncomplete, "artifact-missing", slices.Clone(in.Missing)...)
	}
	for _, finding := range in.Findings {
		add(CheckIdentity, CheckRejected, string(finding.Code), *finding.Artifact)
	}
	var expected *protocol.Digest
	sourceLimited := false
	if slices.Contains(in.Missing, in.Request.Evidence) {
		expected = &in.Request.Evidence
	} else {
		// If the Evidence file could not be measured under the byte cap, this
		// invocation cannot form a truthful Evidence identity for a companion.
		if in.EvidenceRaw == nil {
			return nil, rejection.New(rejection.LengthMismatch, "Evidence cannot be measured under its byte limit")
		}
		doc.Evidence.ContentDigest = protocol.Digest(sha256.Sum256(in.EvidenceRaw))
		domain, parseErr := in.EvidenceIdentity()
		if parseErr != nil {
			// A parser limit establishes neither a document ID nor a defect
			// that would justify a rejection with an unavailable ID.
			if code, _ := rejection.CodeOf(parseErr); code == rejection.ResourceLimit {
				return nil, parseErr
			}
			add(CheckStrictParse, CheckRejected, v02ParseCode(parseErr), in.Request.Evidence)
		} else {
			doc.Evidence.DomainDigest = domain
			doc.Evidence.DomainAvailable = true
			if doc.Evidence.ContentDigest == in.Request.Evidence {
				review, err := in.VerifySource()
				doc.RemainingTrust = review.Trust
				for _, check := range review.PolicyChecks {
					addCheck(v02SemanticDefinition(check))
				}
				if err != nil {
					code, _ := rejection.CodeOf(err)
					switch code {
					case rejection.ResourceLimit:
						sourceLimited = true
					case "source-binding-mismatch", rejection.ManifestCoverage:
						add(CheckIdentity, CheckRejected, string(code), in.Request.Evidence)
					case rejection.InvalidStateSupport:
						add(CheckStateSupport, CheckRejected, string(code), in.Request.Evidence)
					default:
						add(CheckStrictParse, CheckRejected, v02ParseCode(err), in.Request.Evidence)
					}
				} else if len(in.Missing) == 0 && len(in.Findings) == 0 {
					add(CheckStrictParse, CheckPassed, "verification-checked", in.Request.Evidence)
					add(CheckIsolation, CheckPassed, "checker-identity")
					unverified := review.Interruptions
					if in.Request.Source.Backend {
						complete := false
						if ledger.Activate() == nil {
							findings, resolved := in.VerifyAXTable(ledger)
							unverified = slices.DeleteFunc(unverified, func(pin protocol.Digest) bool {
								return slices.Contains(resolved, pin)
							})
							for _, finding := range findings {
								addCheck(v02SemanticDefinition(finding))
								complete = complete || finding.Kind == string(CheckConclusion) && finding.Outcome == string(CheckPassed)
							}
						}
						if !complete {
							add(CheckProofSupport, CheckIncomplete, "proof-support-unsupported", in.Request.Evidence)
						}
						add(CheckIdentity, CheckPassed, "source-binding", in.Request.Source.Batch, in.Request.Source.Contract)
					} else {
						add(CheckIdentity, CheckPassed, "source-binding", in.Request.Evidence)
						add(CheckProofSupport, CheckIncomplete, "proof-support-unsupported", in.Request.Evidence)
					}
					if len(unverified) != 0 {
						add(CheckStateSupport, CheckIncomplete, "interruption-cause-unverified", unverified...)
					}
				}
			}
		}
	}
	if err := ledger.Activate(); err != nil || sourceLimited {
		// A measured, malformed document already carries a rejection. Keep
		// independent resource exhaustion visible even without a domain ID.
		add(CheckStateSupport, CheckIncomplete, "source-unavailable")
	}
	present := make(map[CheckKind]bool)
	for _, check := range doc.Checks {
		present[check.Definition.Kind] = true
	}
	hasBlocking := slices.ContainsFunc(doc.Checks, func(check Check) bool {
		return check.Definition.Outcome == CheckRejected || check.Definition.Outcome == CheckIncomplete
	})
	if !hasBlocking {
		for _, kind := range requiredCheckKinds {
			if !present[kind] {
				add(CheckStateSupport, CheckIncomplete, "source-unavailable", in.Request.Evidence)
				break
			}
		}
	}
	sort.Slice(doc.Checks, func(i, j int) bool { return doc.Checks[i].ID.String() < doc.Checks[j].ID.String() })
	doc.Checks = slices.CompactFunc(doc.Checks, func(a, b Check) bool { return a.ID == b.ID })
	doc.Outcome = aggregateV02Checks(doc.Checks, doc.RemainingTrust)

	raw, err := encodeCompanion(doc, true, expected)
	if err != nil {
		return nil, err
	}
	if _, err := strictjson.ParseCanonical(raw, strictjson.Limits{MaxBytes: 1 << 20, MaxDepth: 128, MaxItems: 10000, MaxSteps: 1000000}); err != nil {
		return nil, err
	}
	return raw, nil
}

func v02SemanticDefinition(check bundle.V02SemanticCheck) CheckDefinition {
	def := CheckDefinition{Kind: CheckKind(check.Kind), Outcome: CheckOutcome(check.Outcome), Codes: []string{check.Code}}
	for _, refs := range []struct {
		kind RefKind
		ids  []protocol.Digest
	}{{RefArtifact, check.Artifacts}, {RefObligation, check.Obligations}, {RefTrust, check.Trust}} {
		for _, pin := range refs.ids {
			def.Refs = append(def.Refs, Ref{Kind: refs.kind, ID: pin})
		}
	}
	return def
}

func aggregateV02Checks(checks []Check, trust []protocol.Digest) Outcome {
	if refs := checkIDs(checks, CheckRejected); len(refs) != 0 {
		return Outcome{Kind: ResultRejected, Refs: refs}
	}
	if refs := checkIDs(checks, CheckIncomplete); len(refs) != 0 {
		return Outcome{Kind: ResultIncomplete, Refs: refs}
	}
	if len(trust) != 0 {
		return Outcome{Kind: ResultAcceptedWithTrust, Refs: checkIDs(checks, CheckTrusted)}
	}
	return Outcome{Kind: ResultAccepted}
}

func v02ParseCode(err error) string {
	code, _ := rejection.CodeOf(err)
	switch code {
	case rejection.MissingRequiredMember, rejection.UnknownMember, rejection.UnsupportedVersion,
		rejection.UnknownTag, rejection.InvalidUTF8, rejection.InvalidJSON, rejection.DuplicateMember,
		rejection.JSONNumberOrNull, rejection.NoncanonicalJSON, rejection.NoncanonicalOrder:
		return string(code)
	default:
		return "invalid-json"
	}
}
