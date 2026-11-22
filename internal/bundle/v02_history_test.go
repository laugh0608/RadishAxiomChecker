package bundle

import (
	"slices"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
)

func TestAXLatestUnresolvedSelectsLastReasonAndAllMatchingTerminals(t *testing.T) {
	history := []axUnresolved{
		{execution: "c", reason: "resource-exhausted"},
		{execution: "b", reason: "timeout"},
		{execution: "a", reason: "resource-exhausted"},
	}
	reason, attempts := axLatestUnresolved(history)
	if reason != "resource-exhausted" || !slices.Equal(attempts, []string{"a", "c"}) {
		t.Fatalf("wrong unresolved support: %s %v", reason, attempts)
	}
}

func TestAXStateRejectsUnknownFromAnotherTarget(t *testing.T) {
	inv := evidenceInventory{executions: map[string]executionV02{
		"earlier": {Obligation: "ours"},
		"other":   {Obligation: "theirs"},
	}}
	target := axiomir.ObligationDefinition{Kind: "numeric-range", Expectation: "prove"}
	for _, test := range []struct {
		name     string
		attempts []string
		valid    bool
	}{
		{"own attempt", []string{"earlier"}, true},
		{"different target", []string{"other"}, false},
		{"empty attempt list", []string{}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, valid := checkAXState(inv, evidenceEntryV02{ID: "ours", Result: encodeV02(map[string]any{
				"kind": "unknown", "reason": "timeout", "attempts": test.attempts,
			})}, target, true)
			if state != "unknown" || valid != test.valid {
				t.Fatalf("state = %q, valid = %t", state, valid)
			}
		})
	}
}

func TestAXProgramConclusionPreservesDecisiveFailures(t *testing.T) {
	for _, test := range []struct {
		failed, unknown []string
		want            string
		refs            []string
	}{
		{[]string{"failure"}, []string{"unknown"}, "violated", []string{"failure"}},
		{nil, []string{"unknown"}, "inconclusive", []string{"unknown"}},
		{nil, nil, "satisfied", []string{}},
	} {
		kind, refs := axProgramConclusion(test.failed, test.unknown)
		if kind != test.want || refs == nil || !slices.Equal(refs, test.refs) {
			t.Fatalf("conclusion = %q %v, want %q %v", kind, refs, test.want, test.refs)
		}
	}
}

func TestAXTargetCheckWithoutObligationDoesNotInventReference(t *testing.T) {
	check := axTargetCheck("conclusion-recompute", "passed", "result-aggregation", "")
	if len(check.Obligations) != 0 {
		t.Fatalf("invented obligation reference: %v", check.Obligations)
	}
}
