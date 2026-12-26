package checkercli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"radishaxiom.dev/independent-checker-go/internal/checkresult"
	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/strictjson"
)

const exchangeContractPin = "sha256:b060d887493f3d7999ad0aeb0464e669b0bd57ef445106bafe5d2b0dc1bd9317"

func digestV02(raw []byte) string {
	return protocol.Digest(sha256.Sum256(raw)).String()
}

func evidenceArgs(t *testing.T, evidence []byte, items int) (string, []string) {
	t.Helper()
	expected := digestV02(evidence)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "blobs", "sha256"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`{"artifacts":[{"byte_length":"` + strconv.Itoa(len(evidence)) + `","content_digest":"` + expected +
		`","format":"axiom-evidence","format_version":"0.2","roles":["evidence"]}],"bundle_version":"0.2"}`)
	request := []byte(`{"assurance_policy":{"allowed_trust_categories":[],"proof_support":"attestation-allowed"},"bundle_manifest":"` +
		protocol.DomainDigest("axiom-independent-check-v0.2:manifest", manifest).String() + `","checker_profile":{"name":"keyed-finite-table-independent-check","version":"0.2"},"evidence":"` +
		expected + `","limits":[{"name":"artifact-bytes","unit":"byte","value":"1048576"},{"name":"bundle-bytes","unit":"byte","value":"1048576"},` +
		`{"name":"collection-items","unit":"item","value":"` + strconv.Itoa(items) + `"},{"name":"json-depth","unit":"level","value":"32"},` +
		`{"name":"semantic-steps","unit":"step","value":"1000000"},{"name":"wall-clock","unit":"millisecond","value":"5000"},` +
		`{"name":"working-memory","unit":"byte","value":"67108864"}],"request_version":"0.2","source_binding":{"kind":"no-backend","scope":"simulation"}}`)
	for name, raw := range map[string][]byte{"request.jcs": request, "manifest.jcs": manifest} {
		if err := os.WriteFile(filepath.Join(root, name), raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"check-v0.2", "--bundle-root=" + root, "--request-pin=" + digestV02(request), "--contract-pin=" + exchangeContractPin}
	return filepath.Join(root, "blobs", "sha256", strings.TrimPrefix(expected, "sha256:")), args
}

func TestCandidateMissingEvidenceBinding(t *testing.T) {
	evidence := []byte("{}")
	expected := digestV02(evidence)
	path, args := evidenceArgs(t, evidence, 10000)
	doc := invokeExchangeTest(t, args)
	if doc.Result.Kind != "incomplete" || doc.Evidence.Expected != expected || doc.Evidence.Measured != "" ||
		doc.Evidence.Document.Kind != "unavailable" || !slices.Equal(doc.Missing, []string{expected}) {
		t.Fatalf("wrong missing Evidence binding: %+v", doc)
	}
	actual := []byte("[]")
	if err := os.WriteFile(path, actual, 0644); err != nil {
		t.Fatal(err)
	}
	doc = invokeExchangeTest(t, args)
	if doc.Result.Kind != "rejected" || doc.Evidence.Expected != "" || doc.Evidence.Measured != digestV02(actual) ||
		!doc.hasCode("digest-mismatch") || len(doc.Missing) != 0 {
		t.Fatalf("wrong measured Evidence binding: %+v", doc)
	}
	args[2] = "--request-pin=" + expected
	var stdout, stderr bytes.Buffer
	if status := Run(args, strings.NewReader(""), &stdout, &stderr, exchangeIdentity); status == 0 || stdout.Len() != 0 ||
		!strings.Contains(stderr.String(), "request-authority-mismatch") {
		t.Fatal("wrong caller pin was not refused")
	}
}

func TestCandidateEvidenceHardLimitFailsInvocation(t *testing.T) {
	for name, input := range map[string]string{
		"items": `[` + strings.Repeat(`"x",`, 10000) + `"x"]`,
		"depth": strings.Repeat("[", 129) + strings.Repeat("]", 129),
	} {
		t.Run(name, func(t *testing.T) {
			raw := []byte(input)
			path, args := evidenceArgs(t, raw, 20000)
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			status := Run(args, strings.NewReader(""), &stdout, &stderr, exchangeIdentity)
			if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), ": resource-limit at byte ") {
				t.Fatalf("expected resource failure without companion, got status %d, %d bytes, %s", status, stdout.Len(), stderr.String())
			}
		})
	}
}

func TestCandidateRejectionKeepsBudgetFinding(t *testing.T) {
	for _, items := range []int{1, 10000} {
		t.Run(strconv.Itoa(items), func(t *testing.T) {
			raw := []byte("!")
			path, args := evidenceArgs(t, raw, items)
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			doc := invokeExchangeTest(t, args)
			if doc.Result.Kind != "rejected" || doc.Evidence.Measured != digestV02(raw) ||
				doc.Evidence.Document.Kind != "unavailable" || !doc.hasCode("invalid-json") ||
				doc.hasCode("source-unavailable") != (items == 1) {
				t.Fatalf("wrong syntax or resource diagnosis: %+v", doc)
			}
		})
	}
}

type exchangeResult struct {
	Evidence struct {
		Expected string                `json:"expected_content_digest"`
		Measured string                `json:"content_digest"`
		Document struct{ Kind string } `json:"document_digest"`
	}
	Missing []string `json:"missing_artifacts"`
	Trust   []string `json:"remaining_trust"`
	Result  struct{ Kind string }
	Checks  []struct{ Definition struct{ Codes []string } }
}

func (doc exchangeResult) hasCode(want string) bool {
	for _, check := range doc.Checks {
		if slices.Contains(check.Definition.Codes, want) {
			return true
		}
	}
	return false
}

func invokeExchangeTest(t *testing.T, args []string) exchangeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if status := Run(args, strings.NewReader(""), &stdout, &stderr, exchangeIdentity); status != 0 {
		t.Fatalf("checker status %d: %s", status, stderr.String())
	}
	if _, err := strictjson.ParseCanonical(stdout.Bytes(), strictjson.Limits{MaxBytes: 1 << 20, MaxDepth: 128, MaxItems: 10000, MaxSteps: 1000000}); err != nil {
		t.Fatal(err)
	}
	var doc exchangeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func exchangeIdentity() (InvocationIdentity, error) {
	source := protocol.Digest(sha256.Sum256([]byte("test source")))
	binary := protocol.Digest(sha256.Sum256([]byte("test binary")))
	boundary := checkresult.NewSourceBoundary(source, "go1.26.7", "0.2.0-test")
	result := InvocationIdentity{Boundary: boundary, Runtime: checkresult.RuntimeIdentity{CheckerArtifact: binary}}
	for _, c := range boundary.TCB {
		result.Runtime.TCB = append(result.Runtime.TCB, checkresult.RuntimeTCBComponent{Artifact: binary, Category: c.Category, Version: c.Version})
	}
	return result, nil
}
