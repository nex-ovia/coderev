package preview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nex-ovia/coderev/internal/pr/out/ghreview"
)

// fakeRender wraps each blank-line-separated paragraph in <p dir="auto">, like GitHub's renderer.
func fakeRender(md string) string {
	var b strings.Builder
	for _, para := range strings.Split(md, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		b.WriteString(`<p dir="auto">` + para + `</p>`)
	}
	return b.String()
}

// diffOf builds a one-hunk unified diff for path starting at new-side line newStart. Each body
// entry is one full diff line (" ctx", "+add", "-del").
func diffOf(path string, newStart int, body ...string) string {
	return fmt.Sprintf("diff --git a/%[1]s b/%[1]s\n--- a/%[1]s\n+++ b/%[1]s\n@@ -%[2]d +%[2]d @@\n", path, newStart) +
		strings.Join(body, "\n") + "\n"
}

// rowHTML is the exact diff-row markup the page emits for one line.
func rowHTML(cls, num string, sign byte, text string) string {
	return fmt.Sprintf(`<tr class="%s"><td class="num">%s</td><td class="sign">%c</td><td><code>%s</code></td></tr>`,
		cls, num, sign, text)
}

func TestPage(t *testing.T) {
	const repo = "nex-ovia/coderev"

	t.Run("comment on added line", func(t *testing.T) {
		diff := diffOf("a.go", 1, " alpha", " beta", "+gamma", " delta")
		p := ghreview.Payload{
			CommitID: "abcdef1234567",
			Event:    "COMMENT",
			Body:     "summary body",
			Comments: []ghreview.Comment{{Path: "a.go", Line: 3, Side: "RIGHT", Body: "rename gamma please"}},
		}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		for _, want := range []string{"a.go", "L3", "rename gamma please", `class="add hl"`, rowHTML("add hl", "3", '+', "gamma")} {
			if !strings.Contains(s, want) {
				t.Errorf("output missing %q", want)
			}
		}
		if !strings.Contains(s, repo+" · review preview (not posted)") {
			t.Errorf("output missing header line")
		}
	})

	t.Run("range comment", func(t *testing.T) {
		var body []string
		for i := 1; i <= 12; i++ {
			body = append(body, fmt.Sprintf("+row%d", i))
		}
		diff := diffOf("a.go", 1, body...)
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "a.go", StartLine: 10, Line: 12, Side: "RIGHT", Body: "tighten these"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		if !strings.Contains(s, "L10-12") {
			t.Errorf("output missing range label L10-12")
		}
		for n := 10; n <= 12; n++ {
			want := rowHTML("add hl", fmt.Sprint(n), '+', fmt.Sprintf("row%d", n))
			if !strings.Contains(s, want) {
				t.Errorf("row %d not highlighted: missing %q", n, want)
			}
		}
		if got := strings.Count(s, "add hl"); got != 3 {
			t.Errorf("highlighted rows = %d, want 3", got)
		}
	})

	t.Run("context limited to three rows above", func(t *testing.T) {
		var body []string
		for i := 1; i <= 10; i++ {
			body = append(body, fmt.Sprintf("+c%d", i))
		}
		diff := diffOf("a.go", 1, body...)
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "a.go", Line: 8, Side: "RIGHT", Body: "x"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		for _, want := range []string{
			rowHTML("add", "5", '+', "c5"),
			rowHTML("add", "6", '+', "c6"),
			rowHTML("add", "7", '+', "c7"),
			rowHTML("add hl", "8", '+', "c8"),
		} {
			if !strings.Contains(s, want) {
				t.Errorf("output missing context row %q", want)
			}
		}
		for _, hidden := range []string{"<code>c4</code>", "<code>c9</code>"} {
			if strings.Contains(s, hidden) {
				t.Errorf("output shows row outside context window: %s", hidden)
			}
		}
	})

	t.Run("context stops at hunk header", func(t *testing.T) {
		diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n" +
			"@@ -1,2 +1,2 @@\n prev1\n prev2\n" +
			"@@ -10 +10,2 @@\n mid\n+target\n"
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "a.go", Line: 11, Side: "RIGHT", Body: "x"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		if !strings.Contains(s, "<code>mid</code>") {
			t.Errorf("output missing in-hunk context row mid")
		}
		if strings.Contains(s, "prev2") || strings.Contains(s, "prev1") {
			t.Errorf("output crosses hunk header into previous hunk")
		}
		if strings.Contains(s, "@@") {
			t.Errorf("output contains hunk header text")
		}
	})

	t.Run("suggestion block", func(t *testing.T) {
		diff := diffOf("a.go", 1, " alpha", " beta", "+oldLine()", " delta")
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "a.go", Line: 3, Side: "RIGHT", Body: "Use this:\n\n```suggestion\nnewLine()\n```"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		if !strings.Contains(s, "Suggested change") {
			t.Errorf("output missing Suggested change")
		}
		for _, want := range []string{
			`<tr class="del"><td class="sign">-</td><td><code>oldLine()</code></td></tr>`,
			`<tr class="add"><td class="sign">+</td><td><code>newLine()</code></td></tr>`,
		} {
			if !strings.Contains(s, want) {
				t.Errorf("suggestion table missing row %q", want)
			}
		}
		if strings.Contains(s, "SUGGESTIONBLOCK") {
			t.Errorf("output has leftover SUGGESTIONBLOCK placeholder")
		}
	})

	t.Run("comments sorted by diff file order", func(t *testing.T) {
		diff := diffOf("a.go", 1, "+a-line") + diffOf("b.go", 1, "+b-line")
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "b.go", Line: 1, Side: "RIGHT", Body: "B-COMMENT"},
			{Path: "a.go", Line: 1, Side: "RIGHT", Body: "A-COMMENT"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		ia, ib := strings.Index(s, "A-COMMENT"), strings.Index(s, "B-COMMENT")
		if ia < 0 || ib < 0 {
			t.Fatalf("missing comment text: A=%d B=%d", ia, ib)
		}
		if ia > ib {
			t.Errorf("file B rendered before file A")
		}
		if p.Comments[0].Path != "b.go" {
			t.Errorf("caller payload was reordered")
		}
	})

	t.Run("anchor not in diff", func(t *testing.T) {
		diff := diffOf("a.go", 1, "+only line")
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "a.go", Line: 99, Side: "RIGHT", Body: "x"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		if !strings.Contains(string(out), "anchor not found in diff") {
			t.Errorf("output missing anchor-not-found warning")
		}
	})

	t.Run("html escaped in path and code", func(t *testing.T) {
		diff := diffOf("<b>x.go</b>", 1, "+<script>")
		p := ghreview.Payload{Event: "COMMENT", Comments: []ghreview.Comment{
			{Path: "<b>x.go</b>", Line: 1, Side: "RIGHT", Body: "x"},
		}}
		out, err := Page(p, strings.NewReader(diff), repo, fakeRender)
		if err != nil {
			t.Fatalf("Page error: %v", err)
		}
		s := string(out)
		if !strings.Contains(s, "&lt;script&gt;") {
			t.Errorf("code line not escaped")
		}
		if strings.Contains(s, "<script>") {
			t.Errorf("raw <script> leaked into output")
		}
		if !strings.Contains(s, "&lt;b&gt;x.go&lt;/b&gt;") {
			t.Errorf("path not escaped")
		}
	})
}
