// Package doccheck tests the documented repository conventions, offline.
// It is test-only and is never linked into a checker binary.
package doccheck

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"
)

var (
	repo       = os.DirFS("../..")
	inlineLink = regexp.MustCompile(`\[[^]]*\]\(([^)]*)\)`)
	explicitID = regexp.MustCompile(`^<a id="([^"]+)"></a>$`)
	heading    = regexp.MustCompile(`^#{1,6} +(.+)$`)
)

type page struct {
	ids   map[string]bool
	links []string
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(repo, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ATX headings in this repo use plain text or code spans. Preserve the
// hyphens, underscores and spaces that participate in GitHub fragments.
func slug(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(title))
}

func markdown(text string) (page, error) {
	p := page{ids: make(map[string]bool)}
	var fence string
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:3]
			continue
		}
		if m := heading.FindStringSubmatch(line); m != nil {
			base := slug(m[1])
			id := base
			for n := 1; p.ids[id]; n++ {
				id = fmt.Sprintf("%s-%d", base, n)
			}
			p.ids[id] = true
		}
		if m := explicitID.FindStringSubmatch(line); m != nil {
			if p.ids[m[1]] {
				return p, fmt.Errorf("duplicate anchor %q", m[1])
			}
			p.ids[m[1]] = true
		}
		for _, m := range inlineLink.FindAllStringSubmatch(line, -1) {
			p.links = append(p.links, m[1])
		}
	}
	if fence != "" {
		return p, fmt.Errorf("unclosed code fence")
	}
	return p, nil
}

func resolve(root fs.FS, pages map[string]page, from, href string) (string, error) {
	u, err := url.Parse(href)
	if err != nil {
		return "", err
	}
	if (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		return "", nil
	}
	if u.Scheme != "" || u.Host != "" || path.IsAbs(u.Path) || strings.Contains(u.Path, `\`) ||
		(u.Path == "" && u.Fragment == "") {
		return "", fmt.Errorf("expected relative link")
	}
	name := from
	if u.Path != "" {
		name = path.Join(path.Dir(from), u.Path)
	}
	if !fs.ValidPath(name) {
		return "", fmt.Errorf("link outside repository")
	}
	if _, err := fs.Stat(root, name); err != nil {
		return "", err
	}
	if u.Fragment != "" && !pages[name].ids[u.Fragment] {
		return "", fmt.Errorf("missing #%s in %s", u.Fragment, name)
	}
	return name, nil
}

func documents(t *testing.T) map[string]page {
	t.Helper()
	names := []string{"README.md", "AGENTS.md", "CLAUDE.md", "CODE_OF_CONDUCT.md", "CONTRIBUTING.md", "SECURITY.md", ".github/PULL_REQUEST_TEMPLATE.md"}
	err := fs.WalkDir(repo, "docs", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(name) == ".md" {
			names = append(names, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	pages := make(map[string]page)
	for _, name := range names {
		p, err := markdown(read(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pages[name] = p
	}
	return pages
}

func TestNavigation(t *testing.T) {
	pages := documents(t)
	edges := map[string][]string{}
	for from, p := range pages {
		for _, link := range p.links {
			to, err := resolve(repo, pages, from, link)
			if err != nil {
				t.Errorf("%s -> %q: %v", from, link, err)
				continue
			}
			if strings.HasPrefix(to, "docs/") {
				edges[from] = append(edges[from], to)
			}
		}
	}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		for _, to := range edges[name] {
			visit(to)
		}
	}
	visit("docs/README.md")
	if !seen[mapFile] {
		t.Errorf("architecture map unreachable from docs/README.md")
	}
	for name := range pages {
		if strings.HasPrefix(name, "docs/") && !seen[name] {
			t.Errorf("%s unreachable from docs/README.md", name)
		}
	}
	t.Logf("%d Markdown files checked", len(pages))
}

func TestFragments(t *testing.T) {
	const name = "docs/current.md"
	const sample = "## v0.1 能力矩阵\n## 待复核：反例目标归因\n<a id=\"handoff\"></a>\n~~~\n[example](missing)\n~~~"
	p, err := markdown(sample)
	if err != nil || len(p.links) != 0 {
		t.Fatalf("parsed example: %v, %v", p, err)
	}
	root := fstest.MapFS{name: {Data: []byte(sample)}}
	pages := map[string]page{name: p}
	for _, href := range []string{"#v01-能力矩阵", "current.md#待复核反例目标归因", "#handoff"} {
		if _, err := resolve(root, pages, name, href); err != nil {
			t.Errorf("%s: %v", href, err)
		}
	}
	for _, href := range []string{"#能力矩阵", "missing.md", "../../current.md", "/docs/current.md", ""} {
		if _, err := resolve(root, pages, name, href); err == nil {
			t.Errorf("accepted %q", href)
		}
	}
}
