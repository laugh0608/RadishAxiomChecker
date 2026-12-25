package bundle

import (
	"bytes"
	"slices"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
)

// Exercise the source layer after inventory. The assertion concerns agreement
// between declarations, not the contents or authorization of a real tool.
func TestV02LaunchBindingsBeforeMissing(t *testing.T) {
	const mismatch = "source-binding-mismatch"
	for _, terminal := range []string{"completed", "stderr-limit"} {
		for _, tc := range []struct {
			name, change, missing string
			want                  rejection.Code
		}{
			{"consistent", "", "", ""},
			{"request missing", "", "request", ""},
			{"capture missing", "", "capture", ""},
			{"archive missing", "", "archive", ""},
			{"acceptance missing", "", "acceptance", ""},
			{"cli missing", "", "cli", ""},
			{"cli supervisor swap", "cli", "", mismatch},
			{"cli swap missing request", "cli", "request", mismatch},
			{"cli swap missing executable", "cli", "cli", mismatch},
			{"cli swap missing observation", "cli", "observation", mismatch},
			{"cli swap hidden", "cli", "capture", ""},
			{"archive rebound", "archive", "", mismatch},
			{"archive rebound missing bytes", "archive", "archive", mismatch},
			{"archive rebound missing observation", "archive", "observation", mismatch},
			{"archive without request", "archive", "request", ""},
			{"archive without capture", "archive", "capture", ""},
			{"acceptance rebound", "acceptance", "", mismatch},
			{"acceptance rebound missing bytes", "acceptance", "acceptance", mismatch},
			{"acceptance rebound missing observation", "acceptance", "observation", mismatch},
			{"acceptance without request", "acceptance", "request", ""},
			{"acceptance without capture", "acceptance", "capture", ""},
		} {
			t.Run(terminal+"/"+tc.name, func(t *testing.T) {
				base := outputCaseV02{streamCase: "complete", observed: "0", failures: []solveFailureV02{}}
				if terminal == "stderr-limit" {
					base = outputCaseV02{streamCase: "prefix", retained: 65536, observed: "65537", code: terminal}
				}
				in, inv, batch, row, run, wantStatus := base.fixture(t, "")
				changeLaunchV02(t, &in, &inv, &row, &run, tc.change, tc.missing)
				if tc.missing == "capture" {
					wantStatus = ""
				}
				before := slices.Clone(in.Missing)
				status, err := in.verifySolve(inv, batch, row, run, map[string]bool{})
				if !slices.Equal(in.Missing, before) {
					t.Fatalf("missing pins changed from %v to %v", before, in.Missing)
				}
				if code, _ := rejection.CodeOf(err); code != tc.want || (err == nil) != (tc.want == "") {
					t.Fatalf("source check %q, %v, want %q", status, err, tc.want)
				}
				if err == nil && status != wantStatus {
					t.Fatalf("capture status %q, want %q", status, wantStatus)
				}
			})
		}
	}
}

func changeLaunchV02(t *testing.T, in *V02Inspection, inv *evidenceInventory, row *batchEntryV02, run *executionV02, change, missing string) {
	t.Helper()
	type record = map[string]any
	read := func(pin string) record {
		var obj record
		if err := decodeCanonical(in.Blobs[inv.artifacts[pin].ContentDigest], &obj); err != nil {
			t.Fatal(err)
		}
		return obj
	}
	put := func(raw []byte, format, version string) string {
		if raw == nil {
			t.Fatal("invalid synthetic bytes")
		}
		id := digestBytes(raw)
		in.Blobs[id] = raw
		inv.artifacts[id.String()] = protocol.Artifact{ContentDigest: id, Format: format, FormatVersion: version, ByteLength: uint64(len(raw))}
		return id.String()
	}
	bind := func(obj record) string {
		return put(encodeV02(obj), obj["format"].(string), obj["version"].(string))
	}
	capture := read(row.Provenance)
	launch := capture["launch"].(record)
	switch change {
	case "cli":
		launch["cli"], launch["supervisor"] = launch["supervisor"], launch["cli"]
	case "archive", "acceptance":
		desc := inv.artifacts[launch[change].(string)]
		launch[change] = put(bytes.Repeat([]byte("x"), int(desc.ByteLength)), desc.Format, desc.FormatVersion)
	case "":
	default:
		t.Fatal("unexpected change")
	}

	row.Provenance = bind(capture)
	run.Provenance = row.Provenance
	if missing != "" {
		pin := map[string]any{"request": row.Request, "capture": row.Provenance, "observation": capture["observation"]}[missing]
		if pin == nil {
			pin = launch[missing]
		}
		id := inv.artifacts[pin.(string)].ContentDigest
		if in.Blobs[id] == nil {
			t.Fatalf("invalid omission %q", missing)
		}
		delete(in.Blobs, id)
		in.Missing = []protocol.Digest{id}
	}
}
