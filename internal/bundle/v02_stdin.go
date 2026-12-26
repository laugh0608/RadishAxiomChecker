package bundle

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
)

// Stream references have no "ref" member. A present but empty artifact is
// distinct from omission, including for an attempt that never started.
type streamReferenceV02 struct {
	Kind     string
	Artifact *string `json:"artifact,omitempty"`
}

func (s streamReferenceV02) pin() string {
	if s.Artifact == nil {
		return ""
	}
	return *s.Artifact
}

func (s streamReferenceV02) matches(other streamReferenceV02) bool {
	if s.Artifact == nil || other.Artifact == nil {
		return s == other
	}
	return s.Kind == other.Kind && *s.Artifact == *other.Artifact
}

type solveFailureV02 struct {
	Code string
	AtMS string `json:"at_ms"`
}

type solveObservationV02 struct {
	Format, Version, Scope, Invocation, Request, Source string
	ElapsedMS                                           string `json:"elapsed_ms"`
	Cleanup                                             string
	Exit                                                json.RawMessage
	Failures                                            []solveFailureV02
	Scheduled, Started                                  bool
	Stdin, Stdout, Stderr                               streamReferenceV02
	StdoutObserved                                      string `json:"stdout_observed"`
	StderrObserved                                      string `json:"stderr_observed"`
}

func (in V02Inspection) verifyObservedStdin(inv evidenceInventory, query string, terminal terminalV02, obs solveObservationV02) error {
	stdin := obs.Stdin
	if !obs.Started {
		absent := streamReferenceV02{Kind: "absent"}
		if terminal.Kind != "interrupted" || terminal.Code != "tool-unavailable" ||
			stdin.Kind != "absent" || stdin.Artifact != nil || obs.Stdout != absent || obs.Stderr != absent ||
			obs.StdoutObserved != "0" || obs.StderrObserved != "0" || string(obs.Exit) != `{"kind":"unavailable"}` {
			return sourceMismatch("unstarted solve has inconsistent stream or exit facts")
		}
		return nil
	}
	pin := stdin.pin()
	if pin == "" {
		return sourceMismatch("missing observed stdin reference")
	}
	if stdin.Kind == "complete" {
		if pin != query {
			return sourceMismatch("observed stdin differs from solve query")
		}
		return nil
	}
	if stdin.Kind != "prefix" || terminal.Kind != "interrupted" {
		return sourceMismatch("invalid stdin kind for solve terminal")
	}
	if pin == query {
		// Every byte was observed, but EOF was not confirmed.
		return nil
	}

	// InspectV02 already charged and authenticated each available blob once.
	// Check declarations even if either file is missing. Never substitute an
	// empty slice for an undelivered artifact or reconstruct it from the query.
	prefix, ok := inv.artifacts[pin]
	full := inv.artifacts[query]
	if !ok || prefix.Format != "raw-stream" || prefix.FormatVersion != "0.1" || prefix.ByteLength >= full.ByteLength {
		return sourceMismatch("invalid short stdin declaration")
	}
	sent, haveSent := in.Blobs[prefix.ContentDigest]
	original, haveQuery := in.Blobs[full.ContentDigest]
	if haveSent && haveQuery && !bytes.HasPrefix(original, sent) {
		return sourceMismatch("observed stdin differs from solve query")
	}
	return nil
}

func (obs solveObservationV02) validTermination() bool {
	if obs.Cleanup != "confirmed-empty" && obs.Cleanup != "incomplete" {
		return false
	}
	if string(obs.Exit) == `{"kind":"unavailable"}` {
		return true
	}
	var exit struct{ Kind, Code string }
	if decodeStructure(obs.Exit, &exit) != nil || (exit.Kind != "exited" && exit.Kind != "signaled") {
		return false
	}
	_, err := strconv.ParseUint(exit.Code, 10, 32)
	return err == nil && canonicalUint(exit.Code)
}

// Check contradictions before the missing-artifact gate. An ordered failure
// record does not by itself qualify an interruption for semantic support.
func (obs solveObservationV02) validEvents(inv evidenceInventory, terminal terminalV02) bool {
	elapsed, err := strconv.ParseUint(obs.ElapsedMS, 10, 64)
	if err != nil || !canonicalUint(obs.ElapsedMS) || !obs.validTermination() {
		return false
	}
	order := []string{"deadline", "memory", "stdout-limit", "stderr-limit", "exit", "protocol", "cleanup", "tool-unavailable"}
	var previous uint64
	previousRank := -1
	seen := map[string]bool{}
	for i, event := range obs.Failures {
		at, err := strconv.ParseUint(event.AtMS, 10, 64)
		rank := slices.Index(order, event.Code)
		if err != nil || !canonicalUint(event.AtMS) || at > elapsed || rank < 0 ||
			at < previous || (at == previous && rank <= previousRank) ||
			(i == 0 && (terminal.Kind != "interrupted" || terminal.Code != event.Code)) ||
			(event.Code == "deadline" && at < 6000) {
			return false
		}
		previous, previousRank = at, rank
		seen[event.Code] = true
	}
	if seen["deadline"] != (elapsed >= 6000) || (obs.Started && seen["tool-unavailable"]) ||
		(!obs.Started && (!seen["tool-unavailable"] || seen["memory"])) {
		return false
	}
	switch terminal.Code {
	case "deadline", "memory", "stdout-limit", "stderr-limit", "tool-unavailable":
		if !seen[terminal.Code] {
			return false
		}
	}
	return validObservedCount(inv, obs.Stdout, obs.StdoutObserved, solveStdoutLimit, seen["stdout-limit"]) &&
		validObservedCount(inv, obs.Stderr, obs.StderrObserved, solveStderrLimit, seen["stderr-limit"])
}

func validObservedCount(inv evidenceInventory, stream streamReferenceV02, count string, limit uint64, exceeded bool) bool {
	n, err := strconv.ParseUint(count, 10, 64)
	if err != nil || !canonicalUint(count) || (n > limit) != exceeded {
		return false
	}
	if stream.Kind == "absent" {
		return n == 0
	}
	retained := inv.artifacts[stream.pin()].ByteLength
	if exceeded {
		return stream.Kind == "prefix" && retained == limit
	}
	return retained <= n && (stream.Kind != "complete" || retained == n)
}
