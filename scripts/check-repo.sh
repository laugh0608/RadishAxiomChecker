#!/bin/sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repository_root=$(dirname -- "$script_dir")
base_ref=

usage() {
  echo "usage: ./scripts/check-repo.sh [--base-ref <git-ref>]" >&2
  exit 2
}

if [ "$#" -gt 0 ]; then
  [ "$#" -eq 2 ] || usage
  [ "$1" = "--base-ref" ] || usage
  [ -n "$2" ] || usage
  base_ref=$2
fi

cd "$repository_root"

# Original slices and the early planning record predate the metadata rules.
legacy_docs='docs/axiom-evidence-conclusion-v0.1.md
docs/axiom-evidence-concrete-inputs-v0.1.md
docs/axiom-evidence-concrete-outputs-v0.1.md
docs/axiom-evidence-counterexample-targets-v0.1.md
docs/axiom-evidence-counterexample-worlds-v0.1.md
docs/axiom-evidence-obligation-completeness-v0.1.md
docs/axiom-evidence-proof-support-v0.1.md
docs/axiom-evidence-state-support-v0.1.md
docs/axiom-evidence-structure-v0.1.md
docs/axiom-ir-structure-v0.1.md
docs/canonical-companion-v0.1.md
docs/checker-artifact-build-v0.1.md
docs/checker-cli-v0.1.md
docs/checker-payload-distribution-v0.1.md
docs/checker-payload-retention-v0.1.md
docs/checker-source-v0.1.md
docs/independent-result-aggregation-v0.1.md
docs/invocation-resource-budget-v0.1.md
docs/status/2026-11-01-planning-alignment.md'

required_files='AGENTS.md
CLAUDE.md
CODE_OF_CONDUCT.md
CONTRIBUTING.md
LICENSE
README.md
SECURITY.md
go.mod
.editorconfig
.gitattributes
.gitignore
.radish-layout/check.sh
.radish-layout/policy.tsv
.github/PULL_REQUEST_TEMPLATE.md
.github/workflows/checker-payload-candidate.yml
.github/workflows/pr-check.yml
cmd/radishaxiom-checker-distribution-accept/main.go
cmd/radishaxiom-checker-payload-archive/main.go
cmd/radishaxiom-checker-payload-distribution/main.go
docs/README.md
docs/STANDARDS.md
docs/architecture/architecture-map.html
docs/architecture/overview.md
docs/architecture/v0.1-notes.md
docs/checker-exchange-v0.2-review.md
docs/development-plan.md
docs/exchange/real-evidence-handoff.md
docs/status/README.md
docs/status/current.md
docs/topics.md
docs/repository-governance.md
internal/distributionaccept/accept.go
internal/distributionaccept/accept_test.go
internal/payloadarchive/archive.go
internal/payloadarchive/archive_test.go
internal/payloaddistribution/distribution.go
internal/payloaddistribution/distribution_test.go
scripts/doccheck/navigation_test.go
scripts/doccheck/topics_test.go
scripts/doccheck/architecture_test.go
scripts/check-module-closure.sh
scripts/check-repo.sh
scripts/check-source-identity.sh
scripts/update-source-identity.sh
source-identity/checker-source-v0.1.jcs'

printf '%s\n' "$required_files" "$legacy_docs" | while IFS= read -r path; do
  if [ ! -f "$path" ]; then
    echo "required repository file is missing: $path" >&2
    exit 1
  fi
done

expected_claude_pointer='# Claude Code Entry

See @AGENTS.md
'
if [ "$(cat CLAUDE.md; printf x)" != "${expected_claude_pointer}x" ]; then
  echo "CLAUDE.md must match the @AGENTS.md pointer template." >&2
  exit 1
fi

git diff --check
git diff --cached --check

text_files=$(
  {
    git -c core.quotePath=false ls-files '*.go' '*.md' '*.html' '*.mod' '*.sh' '*.yaml' '*.yml' '.editorconfig' '.gitattributes' '.gitignore'
    git -c core.quotePath=false ls-files --others --exclude-standard -- '*.go' '*.md' '*.html' '*.mod' '*.sh' '*.yaml' '*.yml' '.editorconfig' '.gitattributes' '.gitignore'
  } | LC_ALL=C sort -u
)
printf '%s\n' "$text_files" | while IFS= read -r path; do
  [ -n "$path" ] || continue
  [ -f "$path" ] || continue

  first_octets=$(LC_ALL=C head -c 3 "$path" | od -An -tx1 | tr -d ' \n')
  if [ "$first_octets" = "efbbbf" ]; then
    echo "UTF-8 BOM is forbidden: $path" >&2
    exit 1
  fi

  if LC_ALL=C grep -n "$(printf '\r')" "$path" >/dev/null 2>&1; then
    echo "CR bytes are forbidden: $path" >&2
    exit 1
  fi

  if LC_ALL=C grep -n '[[:blank:]]$' "$path" >/dev/null 2>&1; then
    echo "trailing whitespace is forbidden: $path" >&2
    exit 1
  fi

  if [ -s "$path" ]; then
    last_octet=$(tail -c 1 "$path" | od -An -tu1 | tr -d ' \n')
    if [ "$last_octet" != "10" ]; then
      echo "text file must end with LF: $path" >&2
      exit 1
    fi
  fi
done

printf '%s\n' "$text_files" | while IFS= read -r path; do
  case "$path" in
    docs/*.md) ;;
    *) continue ;;
  esac
  [ -f "$path" ] || continue
  first_line=
  IFS= read -r first_line < "$path" || true
  if [ "$first_line" != "---" ]; then
    case "$path" in
      */README.md|*/AGENTS.md|*/CLAUDE.md|*/CHANGELOG.md|*/SKILL.md) continue ;;
    esac
    if printf '%s\n' "$legacy_docs" | grep -Fxq "$path"; then
      continue
    fi
    echo "frontmatter is required in $path" >&2
    exit 1
  fi

  awk '
    function trim(s) {
      sub(/^[ \t\r]+/, "", s)
      sub(/[ \t\r]+$/, "", s)
      return s
    }
    function unquote(s, first, last) {
      s = trim(s)
      if (length(s) >= 2) {
        first = substr(s, 1, 1)
        last = substr(s, length(s), 1)
        if ((first == "\"" && last == "\"") || (first == "\047" && last == "\047")) {
          s = trim(substr(s, 2, length(s) - 2))
        }
      }
      return s
    }
    NR == 1 || closed { next }
    $0 == "---" { closed = 1; next }
    /^[ \t]*($|#)/ { next }
    {
      colon = index($0, ":")
      key = colon ? trim(substr($0, 1, colon - 1)) : ""
      if (colon == 0 || key !~ /^(maintenance|status|statusNote|authority|projectLifecycle|lifecycleNote)$/ || key in fields) {
        printf "invalid or duplicate frontmatter key in %s:%d\n", FILENAME, NR
        err = 1
        next
      }
      fields[key] = unquote(substr($0, colon + 1))
    }
    END {
      if (!closed) {
        printf "unclosed frontmatter in %s\n", FILENAME
        exit 1
      }
      m = fields["maintenance"]
      if (m != "frozen" && m != "living" && m != "normative") {
        printf "missing or invalid frontmatter maintenance in %s: %s\n", FILENAME, m
        err = 1
      }
      has_status = ("status" in fields)
      if (has_status) {
        s = fields["status"]
        if (s != "open" && s != "partial" && s != "done" && s != "blocked" && s != "closed") {
          printf "invalid frontmatter status in %s: %s\n", FILENAME, s
          err = 1
        }
      }
      has_note = ("statusNote" in fields)
      needs_note = (has_status && (fields["status"] == "partial" || fields["status"] == "blocked"))
      if (needs_note && (!has_note || fields["statusNote"] == "")) {
        printf "frontmatter status=%s in %s requires non-empty statusNote\n", fields["status"], FILENAME
        err = 1
      }
      if (has_note) {
        if (!has_status) {
          printf "frontmatter statusNote in %s requires status\n", FILENAME
          err = 1
        }
        if (fields["statusNote"] == "" && !needs_note) {
          printf "frontmatter statusNote in %s must be non-empty\n", FILENAME
          err = 1
        }
      }
      if ("authority" in fields) {
        a = fields["authority"]
        if (a != "reference") {
          printf "invalid frontmatter authority in %s: %s\n", FILENAME, a
          err = 1
        }
      }
      has_lc = ("projectLifecycle" in fields)
      if (has_lc) {
        lc = fields["projectLifecycle"]
        if (lc != "active" && lc != "maintenance" && lc != "paused" && lc != "frozen") {
          printf "invalid frontmatter projectLifecycle in %s: %s\n", FILENAME, lc
          err = 1
        }
      }
      has_ln = ("lifecycleNote" in fields)
      needs_ln = (has_lc && (fields["projectLifecycle"] == "paused" || fields["projectLifecycle"] == "frozen"))
      if (needs_ln && (!has_ln || fields["lifecycleNote"] == "")) {
        printf "frontmatter projectLifecycle=%s in %s requires non-empty lifecycleNote\n", fields["projectLifecycle"], FILENAME
        err = 1
      }
      if (has_ln) {
        if (!has_lc) {
          printf "frontmatter lifecycleNote in %s requires projectLifecycle\n", FILENAME
          err = 1
        }
        if (fields["lifecycleNote"] == "" && !needs_ln) {
          printf "frontmatter lifecycleNote in %s must be non-empty\n", FILENAME
          err = 1
        }
      }
      exit err
    }
  ' "$path" >&2
done

workflow=.github/workflows/pr-check.yml
candidate_workflow=.github/workflows/checker-payload-candidate.yml
checkout_pin='actions/checkout@de0fac2e4500dabe0009e67214ff5f5447ce83dd'
setup_go_pin='actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e'
upload_artifact_pin='actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a'
download_artifact_pin='actions/download-artifact@3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c'

grep -F "$checkout_pin" "$workflow" >/dev/null
grep -F "$setup_go_pin" "$workflow" >/dev/null
grep -F 'name: Candidate Quality' "$workflow" >/dev/null
grep -F 'bash .radish-layout/check.sh --audit' "$workflow" >/dev/null
grep -F 'contents: read' "$workflow" >/dev/null
grep -F '  pull_request:' "$workflow" >/dev/null

if LC_ALL=C grep -E '^  push:' "$workflow" >/dev/null 2>&1; then
  echo "checker PR workflow must not run on ordinary branch pushes." >&2
  exit 1
fi

grep -F 'workflow_dispatch:' "$candidate_workflow" >/dev/null
grep -F 'confirm_candidate_upload:' "$candidate_workflow" >/dev/null
grep -F 'actions: read' "$candidate_workflow" >/dev/null
grep -F 'contents: read' "$candidate_workflow" >/dev/null
grep -F 'runs-on: macos-15' "$candidate_workflow" >/dev/null
grep -F 'retention-days: 90' "$candidate_workflow" >/dev/null
grep -F 'archive: false' "$candidate_workflow" >/dev/null
grep -F 'artifact-ids: ${{ needs.build_upload.outputs.artifact_id }}' "$candidate_workflow" >/dev/null
grep -F 'go run ./cmd/radishaxiom-checker-distribution-accept' "$candidate_workflow" >/dev/null
grep -F 'go run ./cmd/radishaxiom-checker-payload-distribution' "$candidate_workflow" >/dev/null
grep -F '.distribution.tar' "$candidate_workflow" >/dev/null
grep -F "$checkout_pin" "$candidate_workflow" >/dev/null
grep -F "$setup_go_pin" "$candidate_workflow" >/dev/null
grep -F "$upload_artifact_pin" "$candidate_workflow" >/dev/null
grep -F "$download_artifact_pin" "$candidate_workflow" >/dev/null

if LC_ALL=C grep -E '^  (push|pull_request|schedule|workflow_run|repository_dispatch):' "$candidate_workflow" >/dev/null 2>&1; then
  echo "checker payload candidate workflow must remain manual-only." >&2
  exit 1
fi

if LC_ALL=C grep -E '^[[:space:]]*uses:' "$workflow" "$candidate_workflow" |
  LC_ALL=C grep -Ev 'uses: [^@#[:space:]]+@[0-9a-f]{40}([[:space:]]|$)' >/dev/null 2>&1; then
  echo "GitHub Actions must use exact 40-character lowercase commit pins." >&2
  exit 1
fi

if [ -n "$base_ref" ]; then
  git rev-parse --verify "$base_ref^{commit}" >/dev/null
  subjects=$(git log --format='%s' "$base_ref..HEAD")
  printf '%s\n' "$subjects" | while IFS= read -r subject; do
    [ -n "$subject" ] || continue
    if printf '%s\n' "$subject" | LC_ALL=C grep -E '^(feat|fix|docs|refactor|test|chore|ci|build|perf|revert)(\([a-z0-9][a-z0-9._/-]*\))?!?: .+$|^Merge .+$|^Revert ".+"$' >/dev/null; then
      continue
    fi
    echo "commit subject is not Conventional Commits: $subject" >&2
    exit 1
  done
fi

echo "Repository governance checks passed."
