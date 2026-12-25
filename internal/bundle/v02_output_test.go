package bundle

import (
	"bytes"
	"slices"
	"strconv"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
)

// Exercise the source check after manifest inspection. Each case binds newly
// encoded observation and capture bytes, even when a file is withheld.
func TestV02OutputBeforeMissing(t *testing.T) {
	const (
		invalid  = rejection.InvalidStateSupport
		mismatch = "source-binding-mismatch"
	)
	limit := solveFailureV02{"stderr-limit", "5999"}
	stdoutLimit := solveFailureV02{"stdout-limit", "6000"}
	deadline := solveFailureV02{"deadline", "6000"}
	atDeadline := solveFailureV02{"stderr-limit", "6000"}
	for _, tc := range []outputCaseV02{
		{"full prefix", "", "prefix", 65536, "stderr-limit", "65537", nil, ""},
		{"simulation not limited to probe byte", "", "prefix", 65536, "stderr-limit", "65538", nil, ""},
		{"missing prefix", "stderr", "prefix", 65536, "stderr-limit", "65537", nil, ""},
		{"missing observation", "observation", "prefix", 65536, "stderr-limit", "65537", nil, ""},
		{"short declaration", "stderr", "prefix", 65535, "stderr-limit", "65537", nil, invalid},
		{"short with no observation", "observation", "prefix", 65535, "stderr-limit", "65537", nil, invalid},
		{"complete with no observation", "observation", "complete", 65536, "stderr-limit", "65537", nil, invalid},
		{"absent with no observation", "observation", "absent", 0, "stderr-limit", "65537", nil, invalid},
		{"both missing", "both", "prefix", 65536, "stderr-limit", "65537", nil, ""},
		{"both missing short", "both", "prefix", 65535, "stderr-limit", "65537", nil, invalid},
		{"both missing wrong type", "both", "bad-type", 65536, "stderr-limit", "65537", nil, mismatch},
		{"ref is not a stream key", "both", "extra-ref", 65536, "stderr-limit", "65537", nil, rejection.UnknownMember},
		{"count only at limit", "stderr", "prefix", 65536, "stderr-limit", "65536", nil, invalid},
		{"noncanonical count", "stderr", "prefix", 65536, "stderr-limit", "065537", nil, invalid},
		{"different invocation", "stderr", "other-call", 65536, "stderr-limit", "65537", nil, mismatch},
		{"different stream", "stderr", "other-stream", 65536, "stderr-limit", "65537", nil, mismatch},
		{"same length different pin", "stderr", "other-pin", 65536, "stderr-limit", "65537", nil, mismatch},
		{"wrong first cause", "stderr", "prefix", 65536, "deadline", "65537", []solveFailureV02{limit, deadline}, invalid},
		{"deadline tie", "stderr", "prefix", 65536, "deadline", "65537", []solveFailureV02{deadline, atDeadline}, ""},
		{"short secondary limit", "stderr", "prefix", 65535, "deadline", "65537", []solveFailureV02{deadline, atDeadline}, invalid},
		{"reversed tie", "stderr", "prefix", 65536, "stderr-limit", "65537", []solveFailureV02{atDeadline, deadline}, invalid},
		{"limit event missing", "stderr", "prefix", 65536, "deadline", "65537", []solveFailureV02{deadline}, invalid},
		{"complete at limit", "observation", "complete", 65536, "deadline", "65536", []solveFailureV02{deadline}, ""},
		{"too long", "both", "complete", 65537, "deadline", "65537", []solveFailureV02{deadline}, invalid},
		{"empty absent pin", "observation", "empty-pin", 0, "deadline", "0", []solveFailureV02{deadline}, mismatch},
		{"absent", "observation", "absent", 0, "deadline", "0", []solveFailureV02{deadline}, ""},
		{"count smaller than retained", "stderr", "prefix", 65536, "deadline", "65535", []solveFailureV02{deadline}, invalid},
		{"complete count mismatch", "stderr", "complete", 1, "deadline", "2", []solveFailureV02{deadline}, invalid},
		{"missing response complete", "response", "complete", 0, "", "0", []solveFailureV02{}, ""},
		{"missing response prefix", "response", "prefix", 0, "", "0", []solveFailureV02{}, mismatch},
		{"stdout limit cannot use stderr", "observation", "prefix", 65536, "stdout-limit", "65537", nil, invalid},
		{"stdout prefix at exchange cap", "both", "stdout-prefix", 1 << 20, "stdout-limit", "4194305", nil, invalid},
		{"short secondary stdout limit", "", "stdout-prefix", 1 << 20, "deadline", "4194305", []solveFailureV02{deadline, stdoutLimit}, invalid},
		{"secondary stdout needs observation", "observation", "stdout-prefix", 1 << 20, "deadline", "4194305", []solveFailureV02{deadline, stdoutLimit}, ""},
		{"incomplete below limit", "stderr", "prefix", 1, "deadline", "2", []solveFailureV02{deadline}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, inv, batch, row, run, wantStatus := tc.fixture(t, "")
			if want, ok := map[string]int{"": 0, "stderr": 1, "observation": 1, "response": 1, "both": 2}[tc.missing]; !ok || len(in.Missing) != want {
				t.Fatalf("incorrect missing files for %q: %v", tc.missing, in.Missing)
			}
			missing := slices.Clone(in.Missing)
			status, err := in.verifySolve(inv, batch, row, run, map[string]bool{})
			if code, _ := rejection.CodeOf(err); code != tc.want || (err == nil) != (tc.want == "") || (err == nil && status != wantStatus) {
				t.Fatalf("source check %q, %v, want %q", status, err, tc.want)
			}
			if !slices.Equal(in.Missing, missing) {
				t.Fatal("lost missing pins")
			}
			if len(missing) == 0 && err == nil {
				check := in.checkAXSolveInterruption(inv, row, run)
				if check.Outcome != "incomplete" || check.Code != "source-unavailable" {
					t.Fatalf("unverified overrun qualified: %#v", check)
				}
			}
		})
	}
}

// The execution binds the response even when the capture is withheld.
// Only a present capture lets us compare its stream pins with the response.
func TestV02CompletedResponseDeclarations(t *testing.T) {
	for _, missing := range []string{"", "stdout", "stderr", "observation", "capture", "response"} {
		label := "all-present"
		if missing != "" {
			label = "missing-" + missing
		}
		for _, change := range []string{"valid", "short", "leading-zero", "stderr-length", "wrong-type", "wrong-request", "incomplete", "same-length-other-pin"} {
			t.Run(label+"/"+change, func(t *testing.T) {
				tc := outputCaseV02{missing: missing, streamCase: "complete", observed: "0", failures: []solveFailureV02{}}
				in, inv, batch, row, run, _ := tc.fixture(t, change)
				var want rejection.Code
				if change != "valid" && missing != "response" && !(change == "same-length-other-pin" && missing == "capture") {
					want = "source-binding-mismatch"
				}
				before := slices.Clone(in.Missing)
				if (missing == "" && len(before) != 0) || (missing != "" && len(before) != 1) {
					t.Fatalf("unexpected missing files: %v", before)
				}
				status, err := in.verifySolve(inv, batch, row, run, map[string]bool{})
				if code, _ := rejection.CodeOf(err); code != want || (err == nil) != (want == "") {
					t.Fatalf("source check %q, %v, want %q", status, err, want)
				}
				if missing == "capture" && status != "" {
					t.Fatal("inferred solver status without a capture")
				}
				if missing != "capture" && err == nil && status != "unsat" {
					t.Fatal("lost the declared status of a consistent capture")
				}
				if !slices.Equal(in.Missing, before) {
					t.Fatal("lost missing pins")
				}
			})
		}
	}
}

type outputCaseV02 struct {
	name, missing, streamCase string
	retained                  int
	code, observed            string
	failures                  []solveFailureV02
	want                      rejection.Code
}

func (tc outputCaseV02) fixture(t *testing.T, responseChange string) (V02Inspection, evidenceInventory, batchV02, batchEntryV02, executionV02, string) {
	t.Helper()
	type record = map[string]any
	in := V02Inspection{Blobs: map[protocol.Digest][]byte{}}
	inv := evidenceInventory{artifacts: map[string]protocol.Artifact{}}
	add := func(raw []byte, format, version string, missing bool) string {
		if raw == nil {
			t.Fatal("invalid synthetic bytes")
		}
		id := digestBytes(raw)
		inv.artifacts[id.String()] = protocol.Artifact{ContentDigest: id, Format: format, FormatVersion: version, ByteLength: uint64(len(raw))}
		if missing {
			in.Missing = append(in.Missing, id)
		} else {
			in.Blobs[id] = raw
		}
		return id.String()
	}
	launch := map[string]string{}
	for role, format := range map[string]string{
		"acceptance": "tool-acceptance", "archive": "tool-archive", "cli": "tool-executable", "dependencies": "tool-dependencies",
		"host": "host-qualification", "policy": "execution-policy", "qualification": "tool-qualification", "supervisor": "tool-executable",
	} {
		launch[role] = add([]byte(role), format, "0.1", false)
	}
	query := add([]byte("abcd"), "axiom-smtlib2-qf-uflia-query0.3", "0.3", false)
	inv.subject = subjectV02{Kind: "axiom-ir", IR: add([]byte("ir"), "axiom-ir", "0.2", false), Document: digestBytes([]byte("document")).String()}
	set := add([]byte("obligations"), "axiom-obligation-set", "0.2", false)
	target := digestBytes([]byte("target")).String()
	layout := add([]byte("layout"), "axiom-p4-input-layout", "0.1", false)
	symbols := add([]byte("symbols"), "axiom-p4-query-symbols", "0.1", false)
	inv.tools = map[string]toolV02{"solver": {Artifact: launch["cli"], Name: "solver", Version: "1", Roles: []string{"prover"}}}
	request := add(encodeV02(record{
		"format": "axiom-p4-solver-request", "version": "0.2", "adapter": record{}, "limits": record{},
		"tool":           record{"name": "solver", "version": "1", "platform": "sim", "payload_digest": launch["archive"], "acceptance_record_digest": launch["acceptance"]},
		"protocol_rules": "rules", "profile": "profile", "layout": layout, "symbols": symbols,
		"binding": record{"generator_source": add([]byte("generator"), "generator-source", "0.1", false), "ir_artifact": inv.subject.IR, "ir_document_digest": inv.subject.Document,
			"obligation": target, "obligation_set_artifact": set, "semantics_digest": "semantics"},
		"query": record{"raw_digest": query, "byte_length": "4", "artifact_type": "axiom-smtlib2-qf-uflia-query0.3", "dialect": "dialect",
			"encoding_profile": "profile", "query_rules": add([]byte("rules"), "evidence-rule", "0.1", false)},
	}), "axiom-p4-solver-request", "0.2", false)
	stderr := record{"kind": tc.streamCase}
	switch tc.streamCase {
	case "absent":
	case "empty-pin":
		stderr = record{"kind": "absent", "artifact": ""}
	default:
		format := "raw-stream"
		if tc.streamCase == "bad-type" {
			format = "captured-source"
		}
		if tc.streamCase != "complete" {
			stderr["kind"] = "prefix"
		}
		if tc.streamCase == "extra-ref" {
			stderr["ref"] = ""
		}
		stderr["artifact"] = add(bytes.Repeat([]byte{0xff}, tc.retained), format, "0.1", tc.missing == "stderr" || tc.missing == "both")
	}
	invocation := digestBytes([]byte("attempt")).String()
	stdout := record{"kind": "absent"}
	events := tc.failures
	if events == nil {
		events = []solveFailureV02{{"stderr-limit", "5999"}, {"deadline", "6000"}}
	}
	failures := []record{}
	for _, e := range events {
		failures = append(failures, record{"code": e.Code, "at_ms": e.AtMS})
	}
	obs := record{
		"format": "axiom-evidence-capture-observation", "version": "0.1", "scope": "simulation", "invocation": invocation, "request": request,
		"source": add([]byte("source"), "captured-source", "0.1", false), "elapsed_ms": "6000", "cleanup": "confirmed-empty",
		"exit": record{"kind": "unavailable"}, "failures": failures, "scheduled": true, "started": true,
		"stdin": record{"kind": "complete", "artifact": query}, "stdout": stdout, "stderr": stderr, "stdout_observed": "0", "stderr_observed": tc.observed,
	}
	if tc.streamCase == "stdout-prefix" {
		stdout, stderr = stderr, stdout
		obs["stdout"], obs["stderr"] = stdout, stderr
		obs["stdout_observed"], obs["stderr_observed"] = tc.observed, "0"
	}
	if tc.streamCase == "other-call" {
		obs["invocation"] = digestBytes([]byte("prior")).String()
	}
	if tc.streamCase == "other-stream" {
		obs["stderr"] = stdout
	}
	if tc.streamCase == "other-pin" {
		other := add(bytes.Repeat([]byte{0xfe}, tc.retained), "raw-stream", "0.1", false)
		obs["stderr"] = record{"kind": "prefix", "artifact": other}
	}
	wantStatus := "interrupted"
	run := executionV02{Mode: solveMode, Tool: "solver", Obligation: target, Result: terminalV02{Kind: "interrupted", Code: tc.code},
		Inputs: []struct{ Role, Artifact string }{{"canonical-ir", inv.subject.IR}, {"layout", layout}, {"obligation-set", set}, {"query", query}, {"request", request}, {"symbols", symbols}}}
	terminal := record{"kind": "interrupted", "code": tc.code}
	if tc.code == "" {
		wantStatus = "unsat"
		run.Result = terminalV02{Kind: "completed"}
		terminal = record{"kind": "completed", "status": wantStatus}
		stdout["kind"], stdout["artifact"] = "complete", add([]byte("unsat\n"), "raw-stream", "0.1", tc.missing == "stdout")
		obs["elapsed_ms"], obs["stdout_observed"], obs["exit"] = "1", "6", record{"kind": "exited", "code": "0"}
		reply := record{
			"format": "axiom-p4-solver-response-observation", "version": "0.1", "request": request,
			"exit": obs["exit"], "outer_termination": "none",
			"stdout": record{"complete": true, "raw_digest": stdout["artifact"], "byte_length": "6"},
			"stderr": record{"complete": true, "raw_digest": stderr["artifact"], "byte_length": "0"},
		}
		out := reply["stdout"].(record)
		switch responseChange {
		case "", "valid":
		case "short":
			out["byte_length"] = "5"
		case "leading-zero":
			out["byte_length"] = "06"
		case "stderr-length":
			reply["stderr"].(record)["byte_length"] = "1"
		case "wrong-type":
			out["raw_digest"] = add([]byte("source"), "captured-source", "0.1", false)
		case "wrong-request":
			reply["request"] = query
		case "incomplete":
			out["complete"] = false
		case "same-length-other-pin":
			out["raw_digest"] = add([]byte("other\n"), "raw-stream", "0.1", false)
		default:
			t.Fatalf("unexpected response change %q", responseChange)
		}
		response := add(encodeV02(reply), "axiom-p4-solver-response-observation", "0.1", tc.missing == "response")
		run.Outputs = []struct{ Role, Artifact string }{{"response", response}}
	}
	observation := add(encodeV02(obs), "axiom-evidence-capture-observation", "0.1", tc.missing == "observation" || tc.missing == "both")
	batch := batchV02{ProofPolicy: "attestation-allowed", ObligationSet: set}
	capture := add(encodeV02(record{
		"format": "axiom-evidence-backend-capture", "version": "0.1", "scope": "simulation", "invocation": invocation, "request": request,
		"launch": launch, "proof_policy": batch.ProofPolicy, "observation": observation, "stdout": stdout, "stderr": stderr,
		"terminal": terminal,
	}), "axiom-evidence-backend-capture", "0.1", tc.missing == "capture")
	row := batchEntryV02{Provenance: capture, Request: request, Invocation: invocation}
	run.Provenance = capture
	return in, inv, batch, row, run, wantStatus
}

// Exercise verifyBatch after Evidence inventory. Two retries may use one
// request and one byte stream, but their invocation-bound records differ.
func TestV02StdoutOwnership(t *testing.T) {
	const mismatch = "source-binding-mismatch"
	const capBytes = 1 << 20
	for _, tc := range []struct {
		name, reuse, missing string
		size                 int
		want                 rejection.Code
	}{
		{"shared stdout", "", "", capBytes, ""},
		{"shared missing stdout", "", "stdout", capBytes, ""},
		{"missing second observation", "", "observation", capBytes, ""},
		{"missing second capture", "", "capture", capBytes, ""},
		{"prior capture", "capture", "", capBytes, mismatch},
		{"prior missing capture", "capture", "capture", capBytes, mismatch},
		{"prior observation", "observation", "", capBytes, mismatch},
		{"prior missing observation", "observation", "observation", capBytes, mismatch},
		{"unreachable observation", "observation", "capture", capBytes, ""},
		{"interrupted output", "response", "", capBytes, mismatch},
		{"interrupted output missing capture", "response", "capture", capBytes, mismatch},
		{"stderr at cap", "stderr", "", 65536, ""},
		{"missing stderr at cap", "stderr", "stdout", 65536, ""},
		{"stderr over cap", "stderr", "", 65537, rejection.InvalidStateSupport},
		{"stderr over cap missing stream", "stderr", "stdout", capBytes, rejection.InvalidStateSupport},
		{"stderr over cap missing observation", "stderr", "observation", capBytes, rejection.InvalidStateSupport},
		{"unreachable stderr", "stderr", "capture", capBytes, ""},
		{"missing stream is not policy", "policy", "stdout", capBytes, mismatch},
		// Source checks in memory only. The exchange cannot deliver a 4 MiB artifact.
		{"full prefix shared", "", "", 4 << 20, ""},
		{"full prefix missing capture", "", "capture", 4 << 20, ""},
		{"full prefix borrowed observation", "observation", "stdout", 4 << 20, mismatch},
		{"full prefix borrowed capture", "capture", "capture", 4 << 20, mismatch},
		{"full prefix cannot double as stderr", "stderr", "stdout", 4 << 20, rejection.InvalidStateSupport},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := outputCaseV02{streamCase: "stdout-prefix", retained: tc.size, observed: strconv.Itoa(tc.size),
				code: "deadline", failures: []solveFailureV02{{"deadline", "6000"}}}
			if tc.size == 4<<20 {
				base.code, base.observed = "stdout-limit", "4194305"
				base.failures = []solveFailureV02{{"stdout-limit", "5999"}, {"deadline", "6000"}}
			}
			in, inv, ids := base.retry(t, tc.reuse, tc.missing)
			missing := slices.Clone(in.Missing)
			if (tc.missing == "" && len(missing) != 0) || (tc.missing != "" && len(missing) != 1) {
				t.Fatalf("unexpected missing pins %v", missing)
			}
			_, err := in.verifyBatch(inv, ids)
			if code, _ := rejection.CodeOf(err); code != tc.want || (err == nil) != (tc.want == "") {
				t.Fatalf("batch review %v, want %q", err, tc.want)
			}
			if !slices.Equal(in.Missing, missing) {
				t.Fatal("lost missing pins")
			}
		})
	}
}

func (tc outputCaseV02) retry(t *testing.T, reuse, missing string) (V02Inspection, evidenceInventory, []string) {
	t.Helper()
	type record = map[string]any
	in, inv, batch, row, run, _ := tc.fixture(t, "")
	read := func(pin string) record {
		var obj record
		if err := decodeCanonical(in.Blobs[inv.artifacts[pin].ContentDigest], &obj); err != nil {
			t.Fatal(err)
		}
		return obj
	}
	put := func(obj record) string {
		raw := encodeV02(obj)
		if raw == nil {
			t.Fatal("invalid retry record")
		}
		id := digestBytes(raw)
		in.Blobs[id] = raw
		inv.artifacts[id.String()] = protocol.Artifact{ContentDigest: id, Format: obj["format"].(string), FormatVersion: "0.1", ByteLength: uint64(len(raw))}
		return id.String()
	}
	capture := read(row.Provenance)
	observation := capture["observation"].(string)
	obs := read(observation)
	stream := capture["stdout"].(record)["artifact"].(string)
	retry := run
	call := digestBytes([]byte("retry")).String()
	capture["invocation"], obs["invocation"] = call, call
	switch reuse {
	case "stderr":
		capture["stderr"], obs["stderr"] = capture["stdout"], obs["stdout"]
		obs["stderr_observed"] = obs["stdout_observed"]
	case "policy":
		capture["launch"].(record)["policy"] = stream
	case "response":
		retry.Outputs = []struct{ Role, Artifact string }{{"response", stream}}
	case "", "observation", "capture":
	default:
		t.Fatal("unknown reuse")
	}
	if reuse != "capture" {
		if reuse != "observation" {
			observation = put(obs)
			capture["observation"] = observation
		}
		retry.Provenance = put(capture)
	}
	if missing != "" {
		pin := map[string]string{"capture": retry.Provenance, "observation": observation, "stdout": stream}[missing]
		id := inv.artifacts[pin].ContentDigest
		if in.Blobs[id] == nil {
			t.Fatalf("invalid omission %q", missing)
		}
		delete(in.Blobs, id)
		in.Missing = []protocol.Digest{id}
	}
	ids := []string{digestBytes([]byte("first execution")).String(), digestBytes([]byte("second execution")).String()}
	inv.executions = map[string]executionV02{ids[0]: run, ids[1]: retry}
	inv.hostTrust = map[string]bool{ids[0]: true, ids[1]: true}
	entry := func(id, invocation, pin string) record {
		return record{"execution": id, "invocation": invocation, "provenance": pin, "request": row.Request, "upstream": record{"kind": "none"}}
	}
	raw := encodeV02(record{
		"format": "axiom-evidence-backend-batch", "version": "0.2", "scope": "simulation", "contract": backendContractV02,
		"subject": inv.subject.Document, "obligation_set": batch.ObligationSet, "proof_policy": batch.ProofPolicy,
		"executions": []record{entry(ids[0], row.Invocation, run.Provenance), entry(ids[1], call, retry.Provenance)},
	})
	contract, err := protocol.ParseDigest(backendContractV02)
	if err != nil || raw == nil {
		t.Fatal("invalid synthetic batch", err)
	}
	in.Request.Source = protocol.SourceBinding{Backend: true, Contract: contract, Batch: digestBytes(raw)}
	in.Blobs[in.Request.Source.Batch] = raw
	return in, inv, ids
}
