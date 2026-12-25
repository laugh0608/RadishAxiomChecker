package bundle

import (
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/axiomir"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
)

func TestV02StdinBindings(t *testing.T) {
	in := V02Inspection{Blobs: map[protocol.Digest][]byte{}}
	inv := evidenceInventory{artifacts: map[string]protocol.Artifact{}}
	add := func(text, format, version string) string {
		raw := []byte(text)
		id := digestBytes(raw)
		in.Blobs[id] = raw
		inv.artifacts[id.String()] = protocol.Artifact{
			ContentDigest: id, Format: format, FormatVersion: version, ByteLength: uint64(len(raw)),
		}
		return id.String()
	}
	query := add("abcd", "axiom-smtlib2-qf-uflia-query0.3", "0.3")
	short := add("ab", "raw-stream", "0.1")
	wrong := add("aB", "raw-stream", "0.1")
	empty := add("", "raw-stream", "0.1")
	other := add("abcX", "raw-stream", "0.1")
	long := add("abcde", "raw-stream", "0.1")
	symbols := add("a", "axiom-p4-query-symbols", "0.1")
	version := add("abc", "raw-stream", "0.2")
	unknown, blank := digestBytes([]byte("missing")).String(), ""
	interrupted := terminalV02{Kind: "interrupted", Code: "deadline"}
	done := terminalV02{Kind: "completed", Status: "unsat"}
	for _, tc := range []struct {
		name, kind string
		artifact   *string
		end        terminalV02
		ok         bool
	}{
		{"sent", "complete", &query, interrupted, true},
		{"completed", "complete", &query, done, true},
		{"short", "prefix", &short, interrupted, true},
		{"empty reuses stream", "prefix", &empty, interrupted, true},
		{"EOF unconfirmed", "prefix", &query, interrupted, true},
		{"wrong bytes", "prefix", &wrong, interrupted, false},
		{"false complete", "complete", &short, interrupted, false},
		{"different equal length", "prefix", &other, interrupted, false},
		{"overlong", "prefix", &long, interrupted, false},
		{"wrong type", "prefix", &symbols, interrupted, false},
		{"wrong version", "prefix", &version, interrupted, false},
		{"unlisted", "prefix", &unknown, interrupted, false},
		{"empty pin", "prefix", &blank, interrupted, false},
		{"missing pin", "complete", nil, interrupted, false},
		{"unknown kind", "sent", &query, interrupted, false},
		{"started absent", "absent", nil, interrupted, false},
		{"short cannot complete", "prefix", &short, done, false},
		{"unconfirmed EOF cannot complete", "prefix", &query, done, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := solveObservationV02{Started: true, Stdin: streamReferenceV02{tc.kind, tc.artifact}}
			err := in.verifyObservedStdin(inv, query, tc.end, obs)
			if code, _ := rejection.CodeOf(err); (err == nil) != tc.ok || (err != nil && code != "source-binding-mismatch") {
				t.Fatalf("stdin verification: %v", err)
			}
		})
	}

	// Undelivered bytes defer comparison to the existing missing-artifact
	// result. Contradictions in available descriptors remain rejections.
	for _, lost := range []string{short, query} {
		id := inv.artifacts[lost].ContentDigest
		raw := in.Blobs[id]
		delete(in.Blobs, id)
		in.Missing = []protocol.Digest{id}
		obs := solveObservationV02{Started: true, Stdin: streamReferenceV02{"prefix", &short}}
		if err := in.verifyObservedStdin(inv, query, interrupted, obs); err != nil || len(in.Missing) != 1 || in.Missing[0] != id {
			t.Fatalf("invented mismatch or lost missing pin: %v", err)
		}
		obs.Stdin.Kind = "complete"
		if err := in.verifyObservedStdin(inv, query, interrupted, obs); err == nil {
			t.Fatal("missing blob masked false complete")
		}
		obs.Stdin = streamReferenceV02{"prefix", &other}
		if err := in.verifyObservedStdin(inv, query, interrupted, obs); err == nil {
			t.Fatal("missing blob masked wrong length")
		}
		in.Blobs[id] = raw
	}
}

func TestV02AbsentStdinAndExactKeys(t *testing.T) {
	for _, raw := range []string{
		`{"artifact":"q","kind":"prefix","ref":""}`,
		`{"kind":"absent","ref":"q"}`,
		`{"Artifact":"q","kind":"complete"}`,
		`{"kind":"prefix","length":"0"}`,
	} {
		var stdin streamReferenceV02
		if decodeCanonical([]byte(raw), &stdin) == nil {
			t.Fatalf("non-contract shape accepted: %s", raw)
		}
	}
	absent := streamReferenceV02{Kind: "absent"}
	base := solveObservationV02{
		Stdin: streamReferenceV02{Kind: "absent"}, Stdout: absent, Stderr: absent,
		StdoutObserved: "0", StderrObserved: "0", Exit: []byte(`{"kind":"unavailable"}`), ElapsedMS: "5", Cleanup: "confirmed-empty",
		Failures: []solveFailureV02{{"tool-unavailable", "2"}},
	}
	in, inv := V02Inspection{}, evidenceInventory{}
	terminal := terminalV02{Kind: "interrupted", Code: "tool-unavailable"}
	valid := func(obs solveObservationV02, end terminalV02) bool {
		return in.verifyObservedStdin(inv, "query", end, obs) == nil && obs.validEvents(inv, end)
	}
	if !valid(base, terminal) || valid(base, terminalV02{Kind: "interrupted", Code: "deadline"}) {
		t.Fatal("unstarted attempt must retain tool-unavailable")
	}
	for name, change := range map[string]func(*solveObservationV02){
		"empty artifact":  func(o *solveObservationV02) { o.Stdin.Artifact = new(string) },
		"stdout present":  func(o *solveObservationV02) { o.Stdout.Kind = "complete" },
		"observed stderr": func(o *solveObservationV02) { o.StderrObserved = "1" },
		"exited":          func(o *solveObservationV02) { o.Exit = []byte(`{"code":"0","kind":"exited"}`) },
		"no cause":        func(o *solveObservationV02) { o.Failures = nil },
		"memory":          func(o *solveObservationV02) { o.Failures = append(o.Failures, solveFailureV02{"memory", "3"}) },
	} {
		obs := base
		change(&obs)
		if valid(obs, terminal) {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestV02DeadlineEventOrder(t *testing.T) {
	deadline := solveFailureV02{"deadline", "6000"}
	for _, tc := range []struct {
		name   string
		events []solveFailureV02
		ok     bool
	}{
		{"deadline", []solveFailureV02{deadline}, true},
		{"tie", []solveFailureV02{deadline, {"memory", "6000"}, {"protocol", "6000"}}, true},
		{"wrong cause", []solveFailureV02{{"memory", "5999"}, deadline}, false},
		{"early", []solveFailureV02{{"deadline", "5999"}}, false},
		{"empty", nil, false},
		{"same tick reversed", []solveFailureV02{deadline, {"protocol", "6000"}, {"memory", "6000"}}, false},
		{"duplicate", []solveFailureV02{deadline, deadline}, false},
		{"unknown later", []solveFailureV02{deadline, {"bogus", "6001"}}, false},
		{"unavailable after start", []solveFailureV02{deadline, {"tool-unavailable", "6001"}}, false},
		{"reverse time", []solveFailureV02{deadline, {"exit", "6002"}, {"cleanup", "6001"}}, false},
		{"past observation", []solveFailureV02{deadline, {"memory", "6003"}}, false},
		{"invalid decimal", []solveFailureV02{deadline, {"protocol", "06001"}}, false},
		{"contradictory limit", []solveFailureV02{deadline, {"stderr-limit", "6001"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := solveObservationV02{Started: true, ElapsedMS: "6002", Failures: tc.events, StdoutObserved: "0", StderrObserved: "0",
				Exit: []byte(`{"code":"9","kind":"signaled"}`), Cleanup: "incomplete",
				Stdout: streamReferenceV02{Kind: "absent"}, Stderr: streamReferenceV02{Kind: "absent"}}
			if got := obs.validEvents(evidenceInventory{}, terminalV02{Kind: "interrupted", Code: "deadline"}); got != tc.ok {
				t.Errorf("valid events = %v", got)
			}
		})
	}
}

func TestV02TimeoutStillRequiresValidExitAndCleanup(t *testing.T) {
	obs := solveObservationV02{Cleanup: "confirmed-empty", Exit: []byte(`{"code":"137","kind":"exited"}`)}
	if !obs.validTermination() {
		t.Fatal("a nonzero exit can follow the primary failure")
	}
	obs.Cleanup = "bogus"
	if obs.validTermination() {
		t.Fatal("invalid cleanup")
	}
	obs.Cleanup = "incomplete"
	for _, exit := range []string{`{"kind":"bogus"}`, `{"kind":"exited"}`, `{"code":"0","kind":"unavailable"}`,
		`{"code":"01","kind":"exited"}`, `{"code":"4294967296","kind":"signaled"}`} {
		obs.Exit = []byte(exit)
		if obs.validTermination() {
			t.Fatalf("accepted malformed exit %s", exit)
		}
	}
}

func TestV02TimeoutAndCompletionShareRequestProfile(t *testing.T) {
	request := solverRequestV02{Profile: axSolverProfile, Rules: axSolverRules,
		Tool: []byte(`{"acceptance_record_digest":"a","name":"solver","payload_digest":"b","platform":"sim","version":"1"}`)}
	request.Query.Rules, request.Query.EncodingProfile = axQueryRules, axQueryProfile
	request.Query.Dialect, request.Query.ByteLength = "SMT-LIB-2.6/QF_UFLIA", "4"
	request.Binding.Semantics = "sha256:" + axiomir.SemanticsV02
	run := executionV02{Rule: axSolverRules, Tool: "solver", Inputs: []struct{ Role, Artifact string }{{"query", "q"}}}
	inv := evidenceInventory{artifacts: map[string]protocol.Artifact{"q": {ByteLength: 4}},
		tools: map[string]toolV02{"solver": {Artifact: "c"}}}
	capture := solveSourceV02{Launch: map[string]string{"acceptance": "a", "archive": "b", "cli": "c"}}
	if !request.matchesAXSolve(inv, run, capture) {
		t.Fatal("supported request rejected")
	}
	for _, field := range []*string{&request.Profile, &request.Rules, &request.Query.Rules, &request.Query.EncodingProfile,
		&request.Query.Dialect, &request.Binding.Semantics, &request.Query.ByteLength} {
		original := *field
		*field = "other"
		if request.matchesAXSolve(inv, run, capture) {
			t.Fatalf("accepted changed binding %q", original)
		}
		*field = original
	}
}

// The complete query length belongs to the solver request even when the
// observation records fewer bytes and the query file has not arrived.
func TestV02RequestLengthWithMissingQuery(t *testing.T) {
	query := digestBytes([]byte("abcd"))
	run := executionV02{Inputs: []struct{ Role, Artifact string }{{"query", query.String()}}}
	for _, n := range []string{"4", "2", "04"} {
		raw := encodeV02(map[string]any{
			"format": "axiom-p4-solver-request", "version": "0.2", "adapter": map[string]string{},
			"limits": map[string]string{}, "tool": map[string]string{}, "protocol_rules": "rules",
			"layout": "", "symbols": "", "profile": "profile",
			"binding": map[string]string{"generator_source": "generator", "ir_artifact": "", "ir_document_digest": "",
				"obligation": "", "obligation_set_artifact": "", "semantics_digest": "semantics"},
			"query": map[string]string{"artifact_type": "axiom-smtlib2-qf-uflia-query0.3", "byte_length": n,
				"dialect": "SMT-LIB-2.6/QF_UFLIA", "encoding_profile": "profile", "query_rules": "rules", "raw_digest": query.String()},
		})
		id := digestBytes(raw)
		in := V02Inspection{Blobs: map[protocol.Digest][]byte{id: raw}, Missing: []protocol.Digest{query}}
		inv := evidenceInventory{artifacts: map[string]protocol.Artifact{
			query.String(): {ContentDigest: query, ByteLength: 4, Format: "axiom-smtlib2-qf-uflia-query0.3", FormatVersion: "0.3"},
			id.String():    {ContentDigest: id, ByteLength: uint64(len(raw)), Format: "axiom-p4-solver-request", FormatVersion: "0.2"},
			"generator":    {Format: "generator-source", FormatVersion: "0.1"},
			"rules":        {Format: "evidence-rule", FormatVersion: "0.1"},
		}}
		_, err := in.verifySolverRequest(inv, batchV02{}, batchEntryV02{Request: id.String()}, run)
		if code, _ := rejection.CodeOf(err); (err == nil) != (n == "4") || (err != nil && code != "source-binding-mismatch") {
			t.Errorf("query length %q: %v", n, err)
		}
	}
}
