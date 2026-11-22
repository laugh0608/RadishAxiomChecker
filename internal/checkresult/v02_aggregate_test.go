package checkresult

import (
	"slices"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
)

func TestAggregateV02SelectsAllChecksOfWinningOutcome(t *testing.T) {
	makeCheck := func(label string, outcome CheckOutcome) Check {
		return Check{ID: protocol.DomainDigest("test-check", []byte(label)), Definition: CheckDefinition{Outcome: outcome}}
	}
	passed := makeCheck("passed", CheckPassed)
	trusted := makeCheck("trusted", CheckTrusted)
	incomplete := makeCheck("incomplete", CheckIncomplete)
	rejected := makeCheck("rejected", CheckRejected)
	rejected2 := makeCheck("second rejection", CheckRejected)
	trust := []protocol.Digest{protocol.DomainDigest("test-trust", []byte("retained"))}
	for _, test := range []struct {
		checks []Check
		trust  []protocol.Digest
		kind   ResultKind
		refs   []protocol.Digest
	}{
		{[]Check{passed}, nil, ResultAccepted, nil},
		{[]Check{passed, trusted}, trust, ResultAcceptedWithTrust, []protocol.Digest{trusted.ID}},
		{[]Check{passed, trusted, incomplete}, trust, ResultIncomplete, []protocol.Digest{incomplete.ID}},
		{[]Check{rejected, incomplete, rejected2}, nil, ResultRejected, []protocol.Digest{rejected.ID, rejected2.ID}},
	} {
		outcome := aggregateV02Checks(test.checks, test.trust)
		if outcome.Kind != test.kind || !slices.Equal(outcome.Refs, test.refs) {
			t.Fatalf("bad result aggregation: %+v, want %s %v", outcome, test.kind, test.refs)
		}
	}
}
