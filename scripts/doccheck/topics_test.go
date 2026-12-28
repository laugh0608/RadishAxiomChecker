package doccheck

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// The three tables in topics.md are the index, not a second task tracker.
func table(t *testing.T, text, title string, columns int) [][]string {
	t.Helper()
	_, tail, ok := strings.Cut(text, "\n## "+title+"\n")
	if !ok {
		t.Fatalf("topics.md: missing section %q", title)
	}
	body, _, _ := strings.Cut(tail, "\n## ")
	var rows [][]string
	for line := range strings.Lines(body) {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cols := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cols) != columns {
			t.Fatalf("%s: expected %d columns in %s", title, columns, line)
		}
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
			if cols[i] == "" {
				t.Fatalf("%s: empty column in %s", title, line)
			}
		}
		rows = append(rows, cols)
	}
	if len(rows) < 3 {
		t.Fatalf("empty table in %s", title)
	}
	return rows[2:]
}

func TestTopics(t *testing.T) {
	text := read(t, "docs/topics.md")
	topics := map[string]int{}
	for _, row := range table(t, text, "大专题", 4) {
		if _, exists := topics[row[0]]; exists {
			t.Errorf("duplicate topic %q", row[0])
		}
		topics[row[0]] = 0
	}
	owners := map[string]string{}
	for _, row := range table(t, text, "子专题主要归属", 3) {
		topic := row[0]
		if _, ok := topics[topic]; !ok {
			t.Errorf("unknown topic %q", topic)
		}
		topics[topic]++
		links := inlineLink.FindAllStringSubmatch(row[1], -1)
		if len(links) == 0 {
			t.Errorf("%s: subtopic missing source link", row[1])
		}
		for _, m := range links {
			if other := owners[m[1]]; other != "" {
				t.Errorf("%s: duplicate ownership by %s and %s", m[1], other, topic)
			}
			owners[m[1]] = topic
		}
	}
	for _, topic := range []string{"输入与身份校验", "语义与证据复核", "结论与能力声明", "调用与资源边界", "构建与分发"} {
		if _, ok := topics[topic]; !ok {
			t.Errorf("missing topic: %s", topic)
		}
	}
	for topic, n := range topics {
		if n == 0 {
			t.Errorf("topic without subtopics: %s", topic)
		}
	}
	slicesV01, err := fs.Glob(repo, "docs/*-v0.1.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slicesV01 {
		if owners[strings.TrimPrefix(name, "docs/")] == "" {
			t.Errorf("unassigned slice: %s", name)
		}
	}
	for _, key := range []string{
		"checker-exchange-v0.2-review.md", "exchange/source-and-compatibility.md", "exchange/resource-boundaries.md",
		"evidence/semantic-review-v0.2.md", "evidence/support-review-v0.2.md#history", "evidence/support-review-v0.2.md#conclusion",
	} {
		if owners[key] == "" {
			t.Errorf("unassigned review: %s", key)
		}
	}
	t.Logf("%d topics, %d primary references including %d v0.1 slices", len(topics), len(owners), len(slicesV01))
}

func TestPlanLinks(t *testing.T) {
	text := read(t, "docs/topics.md")
	plan := map[string]int{}
	for _, row := range table(t, text, "活跃工作、任务与验收链", 4) {
		work := inlineLink.FindAllStringSubmatch(row[2], -1)
		state := inlineLink.FindAllStringSubmatch(row[3], -1)
		if !slices.ContainsFunc(state, func(m []string) bool { return strings.HasPrefix(m[1], "status/current.md#") }) {
			t.Errorf("%s: missing current state", row[0])
		}
		if !slices.ContainsFunc(work, func(m []string) bool { return strings.HasPrefix(m[1], "development-plan.md#") }) {
			t.Errorf("%s: missing plan", row[0])
		}
		for _, m := range work {
			if id, ok := strings.CutPrefix(m[1], "development-plan.md#"); ok {
				plan[id]++
				if id == "handoff" && !slices.ContainsFunc(work, func(m []string) bool { return m[1] == "exchange/real-evidence-handoff.md" }) {
					t.Errorf("%s: missing handoff criteria", row[0])
				}
			}
		}
	}
	for _, id := range []string{"handoff", "一反例目标归因", "二同域泛化与能力声明", "三首条完整正向证明链", "四结果解释与外层保证", "五测试资源与可信基"} {
		if plan[id] != 1 {
			t.Errorf("expected one task for plan #%s, got %d", id, plan[id])
		}
	}
}
