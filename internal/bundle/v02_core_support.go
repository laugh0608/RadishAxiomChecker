package bundle

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
	"strconv"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

type axIRUsage struct{ bytes, values, depth uint64 }

// P1's production counter includes the root, object keys, and values. The
// independent checker also charges its own cumulative parsing work.
func coreIRUsage(raw []byte, limits strictjson.Limits) (axIRUsage, error) {
	root, err := strictjson.ParseCanonical(raw, limits)
	if err != nil {
		return axIRUsage{}, err
	}
	result := axIRUsage{bytes: uint64(len(raw))}
	var visit func(strictjson.Value, uint64)
	visit = func(v strictjson.Value, depth uint64) {
		result.values++
		if members, ok := v.Members(); ok {
			result.depth = max(result.depth, depth+1)
			result.values += uint64(len(members))
			for _, member := range members {
				visit(member.Value, depth+1)
			}
		}
		if items, ok := v.Items(); ok {
			result.depth = max(result.depth, depth+1)
			for _, item := range items {
				visit(item, depth+1)
			}
		}
	}
	visit(root, 0)
	return result, nil
}

type axCoreProductionLimits struct {
	ir     axIRUsage
	kernel axiomir.AXCoreLimits
	output uint64
}

func coreProductionLimits(run executionV02) (axCoreProductionLimits, bool) {
	var out axCoreProductionLimits
	limits := map[string]struct {
		unit string
		dest *uint64
	}{
		"max-input-bytes": {"byte", &out.ir.bytes}, "max-nesting": {"level", &out.ir.depth}, "max-values": {"value", &out.ir.values},
	}
	if run.Mode != "strict-ir-v0.2" {
		limits["max-steps"] = struct {
			unit string
			dest *uint64
		}{"step", &out.kernel.Steps}
		limits["max-premise-edges"] = struct {
			unit string
			dest *uint64
		}{"edge", &out.kernel.Edges}
		limits["max-path-bytes"] = struct {
			unit string
			dest *uint64
		}{"byte", &out.kernel.Paths}
		limits["max-output-bytes"] = struct {
			unit string
			dest *uint64
		}{"byte", &out.output}
	}
	if run.Mode == "core-field-origin-v0.1" {
		limits["max-descriptors"] = struct {
			unit string
			dest *uint64
		}{"descriptor", &out.kernel.Descriptors}
	}
	if len(limits) != len(run.Limits) {
		return out, false
	}
	var prev string
	for _, limit := range run.Limits {
		item, ok := limits[limit.Name]
		v, err := strconv.ParseUint(limit.Value, 10, 64)
		if !ok || item.unit != limit.Unit || limit.Name <= prev || err != nil || !canonicalUint(limit.Value) {
			return out, false
		}
		*item.dest = v
		prev = limit.Name
	}
	return out, true
}

func (in V02Inspection) checkAXCoreSupport(doc axiomir.Document, inv evidenceInventory, targets map[string]axiomir.ObligationDefinition, raw []byte,
	ledger *resourcebudget.Ledger) []V02SemanticCheck {
	var checks []V02SemanticCheck
	ev, err := readEvidenceV02(in.EvidenceRaw)
	if err != nil {
		return nil
	}
	type claim struct {
		obligation, execution string
		raw                   json.RawMessage
	}
	claims := make([]claim, 0)
	for _, row := range ev.Obligations {
		target := targets[row.ID]
		if target.Kind != "ir-structure" && target.Kind != "effect-empty" && target.Kind != "field-origin" {
			continue
		}
		var header struct {
			Kind, Execution string
			Support         struct{ Kind, Execution string }
		}
		if json.Unmarshal(row.Result, &header) != nil {
			continue
		}
		var id, mode string
		switch header.Kind {
		case "checked":
			id, mode = header.Execution, "strict-ir-v0.2"
		case "proved":
			// Other proof formats are outside this independent slice.
			if header.Support.Kind != "kernel-replay" {
				continue
			}
			id = header.Support.Execution
			if target.Kind == "effect-empty" {
				mode = "core-empty-effects-v0.1"
			}
			if target.Kind == "field-origin" {
				mode = "core-field-origin-v0.1"
			}
		default:
			continue
		}
		run, ok := inv.executions[id]
		if !ok || run.Obligation != row.ID || run.Mode != mode || run.Result.Kind != "completed" {
			checks = append(checks, axTargetCheck("state-support", "rejected", "invalid-state-support",
				row.ID, in.Request.Evidence.String()))
			continue
		}
		claims = append(claims, claim{row.ID, id, row.Result})
	}
	sort.Slice(claims, func(i, j int) bool {
		a, b := inv.executions[claims[i].execution].Ordinal, inv.executions[claims[j].execution].Ordinal
		return len(a) < len(b) || len(a) == len(b) && a < b
	})
	limits := requestEnvelopeLimits
	limits.Counter = ledger
	usage, err := coreIRUsage(raw, limits)
	if err != nil {
		if len(claims) > 0 {
			checks = append(checks, axTargetCheck("state-support", "incomplete", "source-unavailable", claims[0].obligation, doc.ContentDigest.String()))
		}
		return checks
	}
	for _, claim := range claims {
		if ledger.Checkpoint() != nil {
			break
		}
		run, target := inv.executions[claim.execution], targets[claim.obligation]
		kind, code, pin := "proof-support", "proof-support-mismatch", output(run, "derivation")
		if target.Kind == "ir-structure" {
			kind, code, pin = "concrete-check-replay", "concrete-check-mismatch", output(run, "structure-observation")
		}
		err := in.verifyAXCoreResult(doc, inv, target, run, claim.execution, pin, claim.raw, usage, limits, ledger)
		check := axTargetCheck(kind, "passed", "verification-checked", claim.obligation, pin, doc.ContentDigest.String(), run.Rule)
		if err != nil {
			switch cause, _ := rejection.CodeOf(err); cause {
			case rejection.ResourceLimit, rejection.UnsupportedVersion:
				check = axTargetCheck("state-support", "incomplete", "source-unavailable", claim.obligation, pin)
			default:
				check.Outcome, check.Code = "rejected", code
			}
		}
		checks = append(checks, check)
	}
	return checks
}

func (in V02Inspection) verifyAXCoreResult(doc axiomir.Document, inv evidenceInventory, target axiomir.ObligationDefinition,
	run executionV02, id, pin string, result []byte, usage axIRUsage, limits strictjson.Limits, ledger *resourcebudget.Ledger) error {
	mismatch := rejection.New(rejection.ConcreteCheckMismatch, "core result support differs from independent reconstruction")
	production, ok := coreProductionLimits(run)
	if !ok || usage.bytes > production.ir.bytes || usage.depth > production.ir.depth || usage.values > production.ir.values {
		return mismatch
	}
	for _, artifact := range []struct{ pin, format string }{{run.Rule, "evidence-rule"}, {run.Provenance, "execution-provenance"}} {
		if _, err := in.artifact(inv, artifact.pin, artifact.format, "0.1"); err != nil {
			return err
		}
	}
	ir := doc.ContentDigest.String()
	// The parsed IR, bounded proof graph, and canonical comparison are live
	// together. Reserve logical space using the measured artifact sizes.
	owner := "v0.2-ax-core"
	defer ledger.ReleaseLogical(owner)
	observedBytes := inv.artifacts[pin].ByteLength
	if err := ledger.AcquireLogical(owner, 16*(usage.bytes+observedBytes)); err != nil {
		return err
	}
	var expected map[string]any
	format := "axiom-ir-structure-observation"
	const version = "0.1"
	if target.Kind == "ir-structure" {
		artifacts := []string{ir, pin}
		slices.Sort(artifacts)
		var claim struct {
			Kind, Execution        string
			Assumptions, Artifacts []string
		}
		if output(run, "canonical-ir") != ir || decodeStructure(result, &claim) != nil ||
			claim.Kind != "checked" || claim.Execution != id || !slices.Equal(claim.Artifacts, artifacts) ||
			!coreValidAssumptions(claim.Assumptions, inv) {
			return mismatch
		}
		expected = map[string]any{"kind": "accepted", "document": doc.DomainDigest.String()}
	} else {
		var claim struct {
			Kind        string
			Assumptions []string
			Support     struct{ Kind, Execution string }
		}
		if decodeStructure(result, &claim) != nil || claim.Kind != "proved" || claim.Support.Kind != "kernel-replay" ||
			claim.Support.Execution != id || !coreValidAssumptions(claim.Assumptions, inv) {
			return mismatch
		}
		generator := input(run, "generator-source")
		if _, err := in.artifact(inv, generator, "generator-source", "0.1"); err != nil {
			return err
		}
		var err error
		if target.Kind == "effect-empty" {
			format = "axiom-core-effect-derivation"
			expected, err = doc.RebuildAXEmptyEffects(production.kernel, ledger)
		} else {
			format = "axiom-core-field-origin-derivation"
			expected, err = doc.RebuildAXFieldOrigin(target.Subject, production.kernel, ledger)
		}
		if code, _ := rejection.CodeOf(err); code == "unsupported-axiom-ir-v0.2" {
			return rejection.New(rejection.UnsupportedVersion, "core support is outside the retained IR fragment")
		}
		if err != nil {
			return err
		}
		expected["rule_profile"] = "axiom-" + run.Mode
		expected["format"], expected["format_version"] = format, version
		expected["binding"] = map[string]string{"generator": generator, "ir_artifact": ir, "ir_document_digest": doc.DomainDigest.String(),
			"ir_version": "0.2", "semantics": "sha256:" + axiomir.SemanticsV02, "obligation": run.Obligation,
			"obligation_set_artifact": input(run, "obligation-set")}
	}
	observed, err := in.artifact(inv, pin, format, version)
	if err != nil {
		return err
	}
	if target.Kind != "ir-structure" && uint64(len(observed)) > production.output {
		return mismatch
	}
	expectedRaw, err := encodeV02WithLimits(expected, limits)
	if err != nil {
		return err
	}
	if err := ledger.ChargeSemanticSteps(1 + uint64(len(expectedRaw))/16); err != nil {
		return err
	}
	if err := ledger.Checkpoint(); err != nil {
		return err
	}
	if !bytes.Equal(expectedRaw, observed) {
		return mismatch
	}
	return nil
}

func coreValidAssumptions(ids []string, inv evidenceInventory) bool {
	if ids == nil {
		return false
	}
	for i, id := range ids {
		if _, ok := inv.trustRows[id]; !ok || i > 0 && ids[i-1] >= id {
			return false
		}
	}
	return true
}
