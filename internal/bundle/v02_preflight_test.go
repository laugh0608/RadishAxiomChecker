package bundle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

func TestV02PreflightOrder(t *testing.T) {
	const envelope = "root(3) blobs(1) request.jcs manifest.jcs"
	stream := digestBytes([]byte("abc")).BlobName()
	for _, tc := range []struct {
		name             string
		artifact, bundle int
		missing          bool
		extra            string
		code             rejection.Code
		trace            string
		declared, blocks uint64
	}{
		{"exact request caps", 3, 5, false, "", "", envelope + " sha256(2) " + blobName + " " + stream, 5, 2},
		{"missing last", 3, 5, true, "", "", envelope + " sha256(1) " + blobName, 5, 1},
		{"last over single", 2, 5, false, "", rejection.ResourceLimit, envelope, 0, 0},
		{"last over total", 3, 4, false, "", rejection.ResourceLimit, envelope, 0, 0},
		{"missing over total", 3, 4, true, "blobs/sha256", rejection.ResourceLimit, envelope, 0, 0},
		{"extra root", 3, 5, false, ".", rejection.ManifestCoverage, "root(4)", 0, 0},
		{"extra namespace", 3, 5, false, "blobs", rejection.ManifestCoverage, "root(3) blobs(2)", 0, 0},
		{"extra blobs", 3, 5, false, "blobs/sha256", rejection.ManifestCoverage, envelope + " sha256(3)", 5, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, pins := preflightBundleV02(t, tc.artifact, tc.bundle, 10000, tc.missing)
			if tc.extra != "" {
				for i := range 8 {
					write(t, filepath.Join(root, tc.extra, fmt.Sprintf("%064x", i)), nil)
				}
			}
			var trace []string
			reader := v02Reader{
				list: func(path string, expected int) ([]os.DirEntry, error) {
					entries, err := readBoundedDir(path, expected)
					name := filepath.Base(path)
					if path == root {
						name = "root"
					}
					trace = append(trace, fmt.Sprintf("%s(%d)", name, len(entries)))
					return entries, err
				},
				read: func(path string, limit uint64) ([]byte, uint64, error) {
					trace = append(trace, filepath.Base(path))
					return readRegular(path, limit)
				},
			}
			ledger := resourcebudget.New(nil)
			in, err := reader.inspect(root, pins, ledger)
			if tc.code != "" {
				assertBundleCode(t, err, tc.code)
			} else if err != nil || len(in.Findings) != 0 || len(in.Blobs)+len(in.Missing) != 2 {
				t.Fatalf("inspection: %v, findings %v, missing %v", err, in.Findings, in.Missing)
			} else if tc.missing {
				if len(in.Missing) != 1 || in.Missing[0].BlobName() != stream {
					t.Fatalf("wrong missing stream: %v", in.Missing)
				}
			} else if len(in.Missing) != 0 {
				t.Fatalf("unexpected missing artifacts: %v", in.Missing)
			}
			if got := strings.Join(trace, " "); got != tc.trace {
				t.Fatalf("read order %q, want %q", got, tc.trace)
			}
			if got := ledger.Snapshot(); got.BundleBytes != tc.declared || got.DigestBlocks != tc.blocks {
				t.Fatalf("unexpected charges: %+v", got)
			}
		})
	}
}

// Two sorted descriptors. The last one has two roles but one content digest.
func preflightBundleV02(t *testing.T, artifact, bundle, items int, missing bool) (string, V02Pins) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "blobs", "sha256")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, blobName), []byte("{}"))
	stream := digestBytes([]byte("abc"))
	if !missing {
		write(t, filepath.Join(dir, stream.BlobName()), []byte("abc"))
	}
	manifest := []byte(fmt.Sprintf(
		`{"artifacts":[{"byte_length":"2","content_digest":"sha256:%s","format":"axiom-evidence","format_version":"0.2","roles":["evidence"]},`+
			`{"byte_length":"3","content_digest":"%s","format":"raw-stream","format_version":"0.1","roles":["evidence-artifact","subject"]}],"bundle_version":"0.2"}`,
		blobName, stream.String()))
	request := []byte(fmt.Sprintf(
		`{"assurance_policy":{"allowed_trust_categories":[],"proof_support":"certificate-required"},"bundle_manifest":"%s",`+
			`"checker_profile":{"name":"keyed-finite-table-independent-check","version":"0.2"},"evidence":"sha256:%s","limits":[`+
			`{"name":"artifact-bytes","unit":"byte","value":"%d"},{"name":"bundle-bytes","unit":"byte","value":"%d"},`+
			`{"name":"collection-items","unit":"item","value":"%d"},{"name":"json-depth","unit":"level","value":"128"},`+
			`{"name":"semantic-steps","unit":"step","value":"1000000"},{"name":"wall-clock","unit":"millisecond","value":"5000"},`+
			`{"name":"working-memory","unit":"byte","value":"67108864"}],"request_version":"0.2","source_binding":{"kind":"no-backend","scope":"simulation"}}`,
		protocol.DomainDigest("axiom-independent-check-v0.2:manifest", manifest).String(), blobName, artifact, bundle, items))
	write(t, filepath.Join(root, "manifest.jcs"), manifest)
	write(t, filepath.Join(root, "request.jcs"), request)
	return root, V02Pins{Request: digestBytes(request)}
}

func TestV02CollectionBudgetAtActivation(t *testing.T) {
	// Request: 7 members, 3 nested pairs, 7 limits with 3 members each.
	// Manifest: 2 members, 2 elements with 5 members each, 3 role names.
	const requestItems = 7 + 3*2 + 7*4
	const allItems = requestItems + 2 + 2*6 + 3
	for _, limit := range []int{1, allItems - 1, allItems} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			root, pins := preflightBundleV02(t, 3, 5, limit, false)
			ledger := resourcebudget.New(nil)
			in, err := InspectV02(root, pins, ledger)
			if err != nil || len(in.Blobs) != 2 {
				t.Fatalf("identity inspection: %v, %d blobs", err, len(in.Blobs))
			}
			before := ledger.Snapshot()
			if before.CollectionItems != allItems || before.BundleBytes != 5 || before.DigestBlocks != 2 {
				t.Fatalf("wrong pre-activation charges: %+v", before)
			}
			err = ledger.Activate()
			if limit < allItems {
				assertBundleCode(t, err, rejection.ResourceLimit)
			} else if err != nil {
				t.Fatal(err)
			}
			if ledger.Snapshot() != before {
				t.Fatal("activation must preserve all prior charges")
			}
			assertBundleCode(t, ledger.ChargeCollectionItems(1), rejection.ResourceLimit)
		})
	}
}

func TestV02EvidenceIdentityItemLimit(t *testing.T) {
	// Exercise only envelope identity. The conclusion refs are opaque at
	// this stage. The outer object, profile and refs key cost 13+2+1 items.
	const prefix = `{"artifacts":[],"conclusion":{"refs":["x"`
	const suffix = `]},"digest_algorithm":"sha-256","evidence_version":"0.2","executions":[],"format":"axiom-evidence",` +
		`"obligation_profile":{"name":"keyed-finite-table-verification","version":"0.2"},` +
		`"obligations":[],"producer":"test","subject":{},"tools":[],"trust":[],"uncovered":[]}`
	for _, items := range []int{10000, 10001} {
		t.Run(fmt.Sprint(items), func(t *testing.T) {
			raw := []byte(prefix + strings.Repeat(`,"x"`, items-16-1) + suffix)
			in := V02Inspection{EvidenceRaw: raw}
			id, err := in.EvidenceIdentity()
			if items == 10000 {
				if err != nil || id != protocol.DomainDigest("axiom-evidence-v0.2:document", raw) {
					t.Fatalf("wrong identity at the parser limit: %v, %v", id, err)
				}
			} else {
				assertBundleCode(t, err, rejection.ResourceLimit)
				if id != (protocol.Digest{}) {
					t.Fatal("unexpected document identity beyond the parser limit")
				}
			}
		})
	}
}

func TestV02EvidenceReadBoundary(t *testing.T) {
	// The first descriptor is Evidence (declared 2), the second a 3-byte
	// stream. Only Evidence may be measured up to the per-artifact cap.
	for _, tc := range []struct {
		name, evidence string
		calls, bytes   int
		blocks         uint64
	}{
		{"exact declaration", "{}", 2, 5, 2},
		{"measurable mismatch", "[0]", 2, 6, 2},
		{"over measurement cap", "true", 1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, pins := preflightBundleV02(t, 3, 5, 10000, false)
			dir := filepath.Join(root, "blobs", "sha256")
			write(t, filepath.Join(dir, blobName), []byte(tc.evidence))
			var calls, returned int
			reader := v02Reader{list: readBoundedDir, read: func(path string, limit uint64) ([]byte, uint64, error) {
				raw, size, err := readRegular(path, limit)
				if filepath.Dir(path) == dir {
					calls++
					returned += len(raw)
				}
				return raw, size, err
			}}
			ledger := resourcebudget.New(nil)
			in, err := reader.inspect(root, pins, ledger)
			if len(tc.evidence) > 3 {
				assertBundleCode(t, err, rejection.LengthMismatch)
			} else if err != nil || string(in.EvidenceRaw) != tc.evidence {
				t.Fatalf("measured Evidence %q, error %v", in.EvidenceRaw, err)
			} else if len(tc.evidence) == 2 {
				if len(in.Findings) != 0 || len(in.Blobs) != 2 {
					t.Fatal("intact bundle must remain available")
				}
			} else if len(in.Findings) != 2 || in.Findings[0].Code != rejection.LengthMismatch ||
				in.Findings[1].Code != rejection.DigestMismatch || len(in.Blobs) != 1 {
				t.Fatalf("wrong measured findings: %v", in.Findings)
			}
			got := ledger.Snapshot()
			if calls != tc.calls || returned != tc.bytes || got.BundleBytes != 5 || got.DigestBlocks != tc.blocks {
				t.Fatalf("%d calls, %d bytes, charges %+v", calls, returned, got)
			}
		})
	}
}

func TestV02DirectoryConflictsBeforeBlobReads(t *testing.T) {
	for _, name := range []string{"duplicate root", "duplicate sha256", "directory", "symlink"} {
		t.Run(name, func(t *testing.T) {
			root, pins := preflightBundleV02(t, 3, 5, 10000, true)
			dir := filepath.Join(root, "blobs", "sha256")
			last := filepath.Join(dir, digestBytes([]byte("abc")).BlobName())
			want := rejection.ManifestCoverage
			switch name {
			case "directory":
				want = rejection.IsolationBoundaryViolation
				if err := os.Mkdir(last, 0o700); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				want = rejection.IsolationBoundaryViolation
				if err := os.Symlink(blobName, last); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			reader := v02Reader{
				list: func(path string, expected int) ([]os.DirEntry, error) {
					entries, err := readBoundedDir(path, expected)
					if err == nil && (name == "duplicate root" && path == root || name == "duplicate sha256" && path == dir) {
						entries = append(entries, entries[0])
					}
					return entries, err
				},
				read: func(path string, limit uint64) ([]byte, uint64, error) {
					if filepath.Dir(path) == dir {
						t.Fatal("read blob before checking directory coverage and entry types")
					}
					return readRegular(path, limit)
				},
			}
			_, err := reader.inspect(root, pins, resourcebudget.New(nil))
			assertBundleCode(t, err, want)
		})
	}
}

func TestV02PreflightHardCaps(t *testing.T) {
	const mib = 1 << 20
	for _, tc := range []struct {
		name           string
		full           int
		last, declared uint64
	}{
		{"exact hard caps", 7, mib, 8 * mib},
		{"last over single", 1, mib + 1, 0},
		{"last over total", 8, 1, 0},
		{"overflow", 1, ^uint64(0), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "blobs", "sha256"), 0o700); err != nil {
				t.Fatal(err)
			}
			var in V02Inspection
			for i := 0; i <= tc.full; i++ {
				artifact := protocol.Artifact{ContentDigest: protocol.Digest{byte(i + 1)}, ByteLength: mib}
				if i == tc.full {
					artifact.ByteLength = tc.last
				}
				in.Manifest.Artifacts = append(in.Manifest.Artifacts, artifact)
			}
			ledger := resourcebudget.New(nil)
			err := in.readBlobs(root, ledger, v02Reader{list: readBoundedDir, read: readRegular})
			got := ledger.Snapshot()
			if tc.declared == 0 {
				assertBundleCode(t, err, rejection.ResourceLimit)
			} else if err != nil || len(in.Missing) != 8 {
				t.Fatalf("hard caps: %v, %d missing", err, len(in.Missing))
			}
			if got.BundleBytes != tc.declared || got.DigestBlocks != 0 || tc.declared == 0 && len(in.Missing) != 0 {
				t.Fatalf("unexpected charges or missing artifacts: %+v, %v", got, in.Missing)
			}
		})
	}
}

func TestV02RepeatReadCharges(t *testing.T) {
	const block = 64 << 10
	for _, tc := range []struct {
		name                  string
		declared, actual      uint64
		evidence, wrongDigest bool
		read, blocks          uint64
		code                  rejection.Code
	}{
		{"empty", 0, 0, false, false, 0, 0, ""},
		{"one block", block, block, false, false, block, 1, ""},
		{"one extra byte", block + 1, block + 1, false, false, block + 1, 2, ""},
		{"same length mismatch", block, block, false, true, block, 1, rejection.DigestMismatch},
		{"short", block + 1, block, false, false, block, 0, rejection.LengthMismatch},
		{"long", block, block + 1, false, false, 0, 0, rejection.LengthMismatch},
		{"long evidence", block, block + 1, true, false, block + 1, 2, rejection.LengthMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "blobs", "sha256")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			raw := make([]byte, tc.actual)
			pin := digestBytes(raw)
			if tc.wrongDigest {
				pin[0] ^= 1
			}
			write(t, filepath.Join(dir, pin.BlobName()), raw)
			var attempts, returned uint64
			reader := v02Reader{list: readBoundedDir, read: func(path string, limit uint64) ([]byte, uint64, error) {
				attempts++
				data, length, err := readRegular(path, limit)
				returned += uint64(len(data))
				return data, length, err
			}}
			// Repeat only the blob stage. A normal invocation calls it once.
			ledger := resourcebudget.New(nil)
			for pass := uint64(1); pass <= 2; pass++ {
				var in V02Inspection
				in.Manifest.Artifacts = []protocol.Artifact{{ContentDigest: pin, ByteLength: tc.declared}}
				if tc.evidence {
					in.Request.Evidence = pin
				}
				if err := in.readBlobs(root, ledger, reader); err != nil {
					t.Fatal(err)
				}
				if tc.code != "" {
					if len(in.Findings) != 1 || in.Findings[0].Code != tc.code || len(in.Blobs) != 0 {
						t.Fatalf("wrong findings: %v, %d blobs", in.Findings, len(in.Blobs))
					}
				} else if len(in.Findings) != 0 || len(in.Blobs) != 1 {
					t.Fatalf("unexpected findings: %v, %d blobs", in.Findings, len(in.Blobs))
				}
				if tc.evidence && uint64(len(in.EvidenceRaw)) != tc.actual {
					t.Fatal("missing measured Evidence bytes")
				}
				got := ledger.Snapshot()
				if attempts != pass || returned != pass*tc.read || got.BundleBytes != tc.declared ||
					got.DigestBlocks != pass*tc.blocks || got.SemanticSteps != pass*tc.blocks {
					t.Fatalf("pass %d: %d attempts, %d bytes returned, %+v", pass, attempts, returned, got)
				}
			}
		})
	}
}
