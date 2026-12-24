package bundle

import (
	"os"
	"path/filepath"

	"radishaxiom.dev/independent-checker-go/internal/protocol"
	"radishaxiom.dev/independent-checker-go/internal/rejection"
	"radishaxiom.dev/independent-checker-go/internal/resourcebudget"
)

// V02Pins come from the caller, outside the directory being inspected.
type V02Pins struct {
	Request, ReviewContract protocol.Digest
	Batch                   *protocol.Digest
}

type V02Inspection struct {
	Request     protocol.Request
	RequestRaw  protocol.Digest
	Manifest    protocol.Manifest
	Blobs       map[protocol.Digest][]byte
	Missing     []protocol.Digest
	Findings    []V02Finding
	EvidenceRaw []byte
}

type V02Finding struct {
	Code     rejection.Code
	Artifact *protocol.Digest
}

// These caps apply to the candidate exchange reader. The v0.1 reader and
// backend execution limits have their own separately registered limits.
const candidateBundleBytes = 8 << 20

func InspectV02(root string, pins V02Pins, ledger *resourcebudget.Ledger) (V02Inspection, error) {
	reader := v02Reader{list: readBoundedDir, read: readRegular}
	return reader.inspect(root, pins, ledger)
}

type v02Reader struct {
	list func(string, int) ([]os.DirEntry, error)
	read func(string, uint64) ([]byte, uint64, error)
}

func (reader v02Reader) inspect(root string, pins V02Pins, ledger *resourcebudget.Ledger) (V02Inspection, error) {
	if err := verifyRoot(root, reader.list); err != nil {
		return V02Inspection{}, err
	}
	raw, _, err := reader.read(filepath.Join(root, "request.jcs"), 64<<10)
	if err != nil {
		return V02Inspection{}, err
	}
	out := V02Inspection{RequestRaw: digestBytes(raw)}
	if out.RequestRaw != pins.Request {
		return V02Inspection{}, rejection.New("request-authority-mismatch", "request differs from caller pin")
	}
	limits := requestEnvelopeLimits
	limits.Counter = ledger
	out.Request, err = protocol.ParseRequestV02(raw, limits)
	if err != nil {
		return V02Inspection{}, err
	}
	if err := ledger.Configure(resourceLimits(out.Request)); err != nil {
		return V02Inspection{}, err
	}
	source := out.Request.Source
	if source.Backend != (pins.Batch != nil) || (pins.Batch != nil && source.Batch != *pins.Batch) {
		return V02Inspection{}, rejection.New("source-binding-mismatch", "source batch differs from caller pin")
	}

	raw, _, err = reader.read(filepath.Join(root, "manifest.jcs"), hardArtifactBytes)
	if err != nil {
		return V02Inspection{}, err
	}
	if protocol.DomainDigest("axiom-independent-check-v0.2:manifest", raw) != out.Request.BundleManifest {
		return V02Inspection{}, rejection.New(rejection.RequestBindingMismatch, "request does not bind manifest domain digest")
	}
	out.Manifest, err = protocol.ParseManifestV02(raw, limits)
	if err != nil {
		return V02Inspection{}, err
	}
	if err := verifyRolesV02(out.Request, out.Manifest); err != nil {
		return V02Inspection{}, err
	}
	if err := out.readBlobs(root, ledger, reader); err != nil {
		return V02Inspection{}, err
	}
	return out, nil
}

func verifyRolesV02(request protocol.Request, manifest protocol.Manifest) error {
	roles := map[string]protocol.Artifact{}
	for _, artifact := range manifest.Artifacts {
		for _, role := range []string{"evidence", "backend-contract", "source-batch", "subject"} {
			if !artifact.HasRole(role) {
				continue
			}
			if _, exists := roles[role]; exists {
				return rejection.New(rejection.ManifestCoverage, "duplicate singular manifest role")
			}
			roles[role] = artifact
		}
	}
	require := func(role string, pin protocol.Digest, format string) bool {
		actual, ok := roles[role]
		return ok && actual.ContentDigest == pin && actual.Format == format && actual.FormatVersion == "0.2"
	}
	if !require("evidence", request.Evidence, "axiom-evidence") {
		return rejection.New(rejection.RequestBindingMismatch, "evidence descriptor differs from request")
	}
	if request.Source.Backend {
		if !require("backend-contract", request.Source.Contract, "axiom-evidence-backend-binding-review") ||
			!require("source-batch", request.Source.Batch, "axiom-evidence-backend-batch") {
			return rejection.New("source-binding-mismatch", "backend descriptors differ from request")
		}
	} else if roles["backend-contract"].HasRole("backend-contract") || roles["source-batch"].HasRole("source-batch") {
		return rejection.New("source-binding-mismatch", "backend roles require backend source")
	}
	return nil
}

func (out *V02Inspection) readBlobs(root string, ledger *resourcebudget.Ledger, reader v02Reader) error {
	artifactCap := minLimit(out.Request, "artifact-bytes", hardArtifactBytes)
	bundleCap := minLimit(out.Request, "bundle-bytes", candidateBundleBytes)
	// Check every declaration, including absent files, before listing the
	// content directory or charging any part of the manifest.
	var total uint64
	for _, a := range out.Manifest.Artifacts {
		next, ok := addChecked(total, a.ByteLength)
		if !ok || next > bundleCap || a.ByteLength > artifactCap {
			return rejection.New(rejection.ResourceLimit, "declared artifacts exceed exchange byte limit")
		}
		total = next
	}

	dir := filepath.Join(root, "blobs", "sha256")
	entries, err := reader.list(dir, len(out.Manifest.Artifacts))
	if err != nil {
		return err
	}
	present := make(map[string]bool, len(out.Manifest.Artifacts))
	for _, a := range out.Manifest.Artifacts {
		present[a.ContentDigest.BlobName()] = false
		if err := ledger.ChargeArtifact(a.ContentDigest.String(), a.ByteLength); err != nil {
			return err
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		seen, listed := present[name]
		if !validBlobName(name) || !listed {
			return rejection.New(rejection.ManifestCoverage, "unlisted or noncanonical blob name")
		}
		if seen {
			return rejection.New(rejection.ManifestCoverage, "duplicate blob name")
		}
		present[name] = true
	}
	// Reject visible type conflicts before reading any contents. readRegular
	// still checks each file and its identity when opening it.
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return rejection.New(rejection.IsolationBoundaryViolation, "bundle file must be an ordinary non-symlink file")
		}
	}
	out.Blobs = make(map[protocol.Digest][]byte, len(entries))
	for _, a := range out.Manifest.Artifacts {
		pin := a.ContentDigest
		name := pin.BlobName()
		if !present[name] {
			out.Missing = append(out.Missing, pin)
			continue
		}
		cap := a.ByteLength
		if pin == out.Request.Evidence {
			cap = artifactCap
		}
		raw, length, err := reader.read(filepath.Join(dir, name), cap)
		if err != nil {
			if code, ok := rejection.CodeOf(err); ok && code == rejection.ResourceLimit {
				// Present but unmeasurable Evidence has neither a measured
				// identity nor the missing-file exception. Later blobs cannot
				// make a companion possible.
				if pin == out.Request.Evidence {
					return rejection.New(rejection.LengthMismatch, "Evidence cannot be measured under its byte limit")
				}
				out.Findings = append(out.Findings, V02Finding{Code: rejection.LengthMismatch, Artifact: &pin})
				continue
			}
			return err
		}
		wrongLength := length != a.ByteLength
		if wrongLength {
			out.Findings = append(out.Findings, V02Finding{Code: rejection.LengthMismatch, Artifact: &pin})
			if pin != out.Request.Evidence {
				continue
			}
		}
		if err := ledger.ChargeDigestBytes(length); err != nil {
			return err
		}
		if pin == out.Request.Evidence {
			out.EvidenceRaw = raw
		}
		if digestBytes(raw) != pin {
			out.Findings = append(out.Findings, V02Finding{Code: rejection.DigestMismatch, Artifact: &pin})
			continue
		}
		if !wrongLength {
			out.Blobs[pin] = raw
		}
	}
	return nil
}
