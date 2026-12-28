package doccheck

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

const mapFile = "docs/architecture/architecture-map.html"

type lane struct {
	Kind, Name, Note, Bridge string
	Nodes                    []struct {
		ID, Name, Tag, Hint, Detail, Scope string
		Refs                               map[string]string
		Related                            []string
	}
}

func TestArchitecture(t *testing.T) {
	html := read(t, mapFile)
	const begin = `<script type="application/json" id="map-data">`
	if strings.Count(html, begin) != 1 {
		t.Fatal("expected one map-data script")
	}
	_, tail, _ := strings.Cut(html, begin)
	data, _, ok := strings.Cut(tail, "</script>")
	if !ok {
		t.Fatal("unclosed map-data")
	}
	var lanes []lane
	if err := json.Unmarshal([]byte(data), &lanes); err != nil {
		t.Fatal(err)
	}
	pages := documents(t)
	refs := 0
	check := func(id, href string) {
		refs++
		name, err := resolve(repo, pages, mapFile, href)
		if err != nil || name == "" {
			t.Errorf("%s -> %q: expected local source, got %q (%v)", id, href, name, err)
		}
	}
	for _, m := range regexp.MustCompile(`<a href="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		check("map", m[1])
	}
	kinds := map[string]bool{}
	nodes := map[string]bool{}
	for _, l := range lanes {
		if kinds[l.Kind] || l.Kind == "" || l.Name == "" || l.Note == "" || len(l.Nodes) == 0 {
			t.Errorf("invalid or repeated lane %q", l.Kind)
		}
		kinds[l.Kind] = true
		for _, n := range l.Nodes {
			if nodes[n.ID] || n.ID == "" || n.Name == "" || n.Tag == "" || n.Hint == "" || n.Detail == "" || n.Scope == "" || len(n.Refs) == 0 {
				t.Errorf("incomplete or repeated node %q", n.ID)
			}
			nodes[n.ID] = true
			for label, href := range n.Refs {
				if label == "" {
					t.Errorf("%s: unnamed reference", n.ID)
				}
				check(n.ID, href)
			}
		}
	}
	for _, kind := range []string{"entry", "legacy", "candidate", "boundary", "delivery"} {
		if !kinds[kind] {
			t.Errorf("missing lane %q", kind)
		}
	}
	for _, l := range lanes {
		for _, n := range l.Nodes {
			for _, id := range n.Related {
				if !nodes[id] || id == n.ID {
					t.Errorf("%s: broken related node %q", n.ID, id)
				}
			}
		}
	}
	for _, m := range regexp.MustCompile(`data-open="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		if !nodes[m[1]] {
			t.Errorf("broken shortcut %q", m[1])
		}
	}
	t.Logf("%d lanes, %d nodes, %d local links", len(lanes), len(nodes), refs)
}
