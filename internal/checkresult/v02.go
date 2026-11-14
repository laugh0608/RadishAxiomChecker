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
			add(CheckStrictParse, CheckRejected, v02ParseCode(parseErr), in.Request.Evidence)
		} else {
			doc.Evidence.DomainDigest = domain
			doc.Evidence.DomainAvailable = true
			if doc.Evidence.ContentDigest == in.Request.Evidence {
				trust, interruptions, err := in.VerifySource()
				doc.RemainingTrust = trust
				if err != nil {
					code, _ := rejection.CodeOf(err)
					switch code {
					case "source-binding-mismatch", rejection.ManifestCoverage:
						add(CheckIdentity, CheckRejected, string(code), in.Request.Evidence)
					case rejection.InvalidStateSupport:
						add(CheckStateSupport, CheckRejected, string(code), in.Request.Evidence)
					default:
						add(CheckStrictParse, CheckRejected, v02ParseCode(err), in.Request.Evidence)
					}
				} else if len(in.Missing) == 0 && len(in.Findings) == 0 {
					if in.Request.Source.Backend {
						if ledger.Activate() == nil {
							for _, finding := range in.VerifyAXTable(ledger) {
								def := CheckDefinition{Kind: CheckKind(finding.Kind), Outcome: CheckOutcome(finding.Outcome), Codes: []string{finding.Code}}
								for _, pin := range finding.Artifacts {
									def.Refs = append(def.Refs, Ref{Kind: RefArtifact, ID: pin})
								}
								for _, pin := range finding.Obligations {
									def.Refs = append(def.Refs, Ref{Kind: RefObligation, ID: pin})
								}
								addCheck(def)
							}
						}
						add(CheckIdentity, CheckPassed, "source-binding", in.Request.Source.Batch, in.Request.Source.Contract)
					} else {
						add(CheckIdentity, CheckPassed, "source-binding", in.Request.Evidence)
					}
					if len(interruptions) != 0 {
						add(CheckStateSupport, CheckIncomplete, "interruption-cause-unverified", interruptions...)
					}
					add(CheckProofSupport, CheckIncomplete, "proof-support-unsupported", in.Request.Evidence)
				}
			}
		}
	}
	if err := ledger.Activate(); err != nil {
		if doc.Evidence.DomainAvailable || expected != nil {
			add(CheckStateSupport, CheckIncomplete, "source-unavailable")
		}
	}
	sort.Slice(doc.Checks, func(i, j int) bool { return doc.Checks[i].ID.String() < doc.Checks[j].ID.String() })
	doc.Checks = slices.CompactFunc(doc.Checks, func(a, b Check) bool { return a.ID == b.ID })
	doc.Outcome.Kind = ResultIncomplete
	selected := CheckIncomplete
	for _, check := range doc.Checks {
		if check.Definition.Outcome == CheckRejected {
			doc.Outcome.Kind = ResultRejected
			selected = CheckRejected
			break
		}
	}
	for _, check := range doc.Checks {
		if check.Definition.Outcome == selected {
			doc.Outcome.Refs = append(doc.Outcome.Refs, check.ID)
		}
	}
	raw, err := encodeCompanion(doc, true, expected)
	if err != nil {
		return nil, err
	}
	if _, err := strictjson.ParseCanonical(raw, strictjson.Limits{MaxBytes: 1 << 20, MaxDepth: 128, MaxItems: 10000, MaxSteps: 1000000}); err != nil {
		return nil, err
	}
	return raw, nil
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
