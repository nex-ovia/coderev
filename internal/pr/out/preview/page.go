// Package preview renders a GitHub "create review" payload as a local HTML page that looks like
// the posted review: a summary body, then each inline thread under its diff hunk, with
// ```suggestion blocks shown as "Suggested change" diffs. Markdown goes through a Renderer
// (GH calls GitHub's own renderer). Nothing is posted.
package preview

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/nex-ovia/coderev/internal/pr/out/ghreview"
)

// Renderer turns GitHub-flavoured markdown into HTML.
type Renderer func(md string) string

// row is one diff line. New is the new-side line number; it is 0 for removed lines and hunk headers.
type row struct {
	Kind byte
	New  int
	Text string
}

// diffIndex is a parsed unified diff: file order (with rank lookup) and rows per file path.
type diffIndex struct {
	order []string
	rank  map[string]int
	rows  map[string][]row
}

var (
	fileRe        = regexp.MustCompile(`^\+\+\+ b/(.+)$`)
	hunkRe        = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
	suggestRe     = regexp.MustCompile("(?s)```suggestion\\n(.*?)```")
	placeholderRe = regexp.MustCompile(`<p[^>]*>SUGGESTIONBLOCK(\d+)</p>`)
)

const css = `
body{background:#fff;color:#1f2328;font:14px -apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif;margin:0;padding:24px 16px}
main{max-width:1012px;margin:0 auto}
.box{border:1px solid #d1d9e0;border-radius:6px;margin:16px 0;overflow:hidden}
.box-h{background:#f6f8fa;border-bottom:1px solid #d1d9e0;padding:8px 16px;font-size:13px}
.box-b{padding:16px}
.event{font-weight:600}.event.REQUEST_CHANGES{color:#d1242f}.event.APPROVE{color:#1a7f37}
.file{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;font-weight:600}
table.diff{border-collapse:collapse;width:100%;font:12px ui-monospace,SFMono-Regular,Menlo,monospace}
table.diff td{padding:0 8px;white-space:pre-wrap;vertical-align:top}
td.num{color:#59636e;text-align:right;width:1%;user-select:none}td.sign{width:1%;color:#59636e}
tr.add{background:#dafbe1}tr.del{background:#ffebe9}tr.hl td.num{background:#fff8c5}
.thread{border-top:1px solid #d1d9e0;padding:12px 16px}
.who{font-size:13px;color:#59636e;margin-bottom:8px}.who b{color:#1f2328}
.sugg{border:1px solid #d1d9e0;border-radius:6px;margin:8px 0;overflow:hidden}
.sugg-h{background:#f6f8fa;padding:6px 12px;font-size:12px;border-bottom:1px solid #d1d9e0;display:flex;justify-content:space-between}
.btn{border:1px solid #d1d9e0;border-radius:6px;padding:0 8px;background:#fff}
.markdown-body{background:transparent!important;font-size:14px}
.warn{color:#d1242f;padding:8px 16px}
`

// GH returns a Renderer that calls `gh api markdown` (mode gfm, context repo). When gh fails it
// falls back to the escaped markdown inside a <pre> block.
func GH(repo string) Renderer {
	return func(md string) string {
		in, err := json.Marshal(map[string]string{"text": md, "mode": "gfm", "context": repo})
		if err != nil {
			return escaped(md)
		}
		cmd := exec.Command("gh", "api", "markdown", "--input", "-")
		cmd.Stdin = bytes.NewReader(in)
		out, err := cmd.Output()
		if err != nil {
			return escaped(md)
		}
		return string(out)
	}
}

// escaped is the no-GitHub fallback: the markdown as escaped preformatted text.
func escaped(md string) string {
	return "<pre>" + html.EscapeString(md) + "</pre>"
}

// parseDiff indexes a unified diff by file and new-side line number.
func parseDiff(diff io.Reader) (diffIndex, error) {
	idx := diffIndex{rank: map[string]int{}, rows: map[string][]row{}}
	var cur string
	n := 0
	s := bufio.NewScanner(diff)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for s.Scan() {
		t := s.Text()
		if strings.HasPrefix(t, "diff --git ") {
			// New file section: reset so its "--- a/" header is not read as a removed row.
			cur, n = "", 0
			continue
		}
		if m := fileRe.FindStringSubmatch(t); m != nil {
			cur = m[1]
			if _, ok := idx.rank[cur]; !ok {
				idx.rank[cur] = len(idx.order)
				idx.order = append(idx.order, cur)
			}
			continue
		}
		if m := hunkRe.FindStringSubmatch(t); m != nil {
			n, _ = strconv.Atoi(m[1])
			idx.rows[cur] = append(idx.rows[cur], row{Kind: '@', Text: t})
			continue
		}
		if cur == "" || n == 0 || t == "" || strings.HasPrefix(t, `\`) {
			continue
		}
		switch t[0] {
		case '+', ' ':
			idx.rows[cur] = append(idx.rows[cur], row{Kind: t[0], New: n, Text: t[1:]})
			n++
		case '-':
			idx.rows[cur] = append(idx.rows[cur], row{Kind: '-', Text: t[1:]})
		}
	}
	if err := s.Err(); err != nil {
		return diffIndex{}, fmt.Errorf("preview: read diff: %w", err)
	}
	return idx, nil
}

// isNew reports whether r exists on the new side of the diff.
func isNew(r row) bool {
	return r.Kind == '+' || r.Kind == ' '
}

// newLines returns the new-side text for lines start..end of a file.
func newLines(idx diffIndex, path string, start, end int) []string {
	var out []string
	for _, r := range idx.rows[path] {
		if r.New >= start && r.New <= end && r.Kind != '-' {
			out = append(out, r.Text)
		}
	}
	return out
}

// suggestionHTML renders a ```suggestion block as a "Suggested change" table: the anchored
// original lines as removals, then the replacement as additions.
func suggestionHTML(old []string, repl string) string {
	var b strings.Builder
	b.WriteString(`<div class="sugg"><div class="sugg-h">Suggested change <span class="btn">Commit suggestion</span></div><table class="diff">`)
	for _, l := range old {
		fmt.Fprintf(&b, `<tr class="del"><td class="sign">-</td><td><code>%s</code></td></tr>`, html.EscapeString(l))
	}
	for _, l := range strings.Split(strings.TrimSuffix(repl, "\n"), "\n") {
		fmt.Fprintf(&b, `<tr class="add"><td class="sign">+</td><td><code>%s</code></td></tr>`, html.EscapeString(l))
	}
	b.WriteString(`</table></div>`)
	return b.String()
}

// renderComment renders a comment body. Suggestion blocks are swapped for placeholders before
// rendering so the renderer cannot mangle them, then the placeholders are replaced with the
// suggestion tables.
func renderComment(c ghreview.Comment, idx diffIndex, render Renderer) string {
	start := c.StartLine
	if start == 0 {
		start = c.Line
	}
	old := newLines(idx, c.Path, start, c.Line)
	var blocks []string
	md := suggestRe.ReplaceAllStringFunc(c.Body, func(m string) string {
		sub := suggestRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		blocks = append(blocks, suggestionHTML(old, sub[1]))
		return fmt.Sprintf("\n\nSUGGESTIONBLOCK%d\n\n", len(blocks)-1)
	})
	// The renderer emits <p dir="auto">, so match any <p ...> wrapper.
	return placeholderRe.ReplaceAllStringFunc(render(md), func(m string) string {
		sub := placeholderRe.FindStringSubmatch(m)
		i, err := strconv.Atoi(sub[1])
		if err != nil || i >= len(blocks) {
			return m
		}
		return blocks[i]
	})
}

// hunkHTML shows the commented lines plus up to 3 lines of context above them, never crossing
// into the previous hunk. The anchored lines are highlighted. An anchor missing from the diff
// renders a warning instead.
func hunkHTML(c ghreview.Comment, idx diffIndex) string {
	start := c.StartLine
	if start == 0 {
		start = c.Line
	}
	rows := idx.rows[c.Path]
	first, last := -1, -1
	for i, r := range rows {
		if isNew(r) && r.New == start && first < 0 {
			first = i
		}
		if isNew(r) && r.New == c.Line {
			last = i
		}
	}
	if first < 0 || last < 0 || last < first {
		return `<div class="warn">anchor not found in diff</div>`
	}
	from := first
	for k := 0; k < 3 && from > 0 && rows[from-1].Kind != '@'; k++ {
		from--
	}
	var b strings.Builder
	b.WriteString(`<table class="diff">`)
	for i := from; i <= last; i++ {
		r := rows[i]
		cls, num := "ctx", ""
		switch r.Kind {
		case '+':
			cls = "add"
		case '-':
			cls = "del"
		}
		if r.New > 0 {
			num = strconv.Itoa(r.New)
		}
		if i >= first {
			cls += " hl"
		}
		fmt.Fprintf(&b, `<tr class="%s"><td class="num">%s</td><td class="sign">%c</td><td><code>%s</code></td></tr>`,
			cls, num, r.Kind, html.EscapeString(r.Text))
	}
	b.WriteString(`</table>`)
	return b.String()
}

// rankOf returns the position of path in the diff's file order. Files not in the diff sort after
// all files that are.
func rankOf(idx diffIndex, path string) int {
	if r, ok := idx.rank[path]; ok {
		return r
	}
	return len(idx.order)
}

// shortSHA returns the first 7 characters of a commit id.
func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

// Page renders the preview HTML for p. diff is the unified PR diff: it places each inline comment
// under its hunk and sets the comment order by file. repo labels the page header. render converts
// markdown to HTML; nil escapes the markdown into a <pre> block. Comments are sorted by file
// order in the diff, then by line (stable), and the caller's payload is not modified. A comment
// anchored outside the diff renders an "anchor not found in diff" warning instead of failing.
// The only error is a failed read of diff.
func Page(p ghreview.Payload, diff io.Reader, repo string, render Renderer) ([]byte, error) {
	idx := diffIndex{rank: map[string]int{}, rows: map[string][]row{}}
	if diff != nil {
		var err error
		idx, err = parseDiff(diff)
		if err != nil {
			return nil, err
		}
	}
	if render == nil {
		render = escaped
	}

	comments := append([]ghreview.Comment(nil), p.Comments...)
	sort.SliceStable(comments, func(i, j int) bool {
		a, b := comments[i], comments[j]
		ra, rb := rankOf(idx, a.Path), rankOf(idx, b.Path)
		if ra != rb {
			return ra < rb
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})

	var b strings.Builder
	b.WriteString(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Review preview</title>
<link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/github-markdown-css/5.5.1/github-markdown-light.min.css"><style>`)
	b.WriteString(css)
	b.WriteString(`</style></head><body><main>`)
	fmt.Fprintf(&b, `<h2>%s · review preview (not posted)</h2><div class="box"><div class="box-h"><b>you</b> <span class="event %s">%s</span> · commit <code>%s</code> · %d inline comments</div><div class="box-b markdown-body">%s</div></div>`,
		html.EscapeString(repo),
		html.EscapeString(p.Event),
		html.EscapeString(strings.ToLower(strings.ReplaceAll(p.Event, "_", " "))),
		html.EscapeString(shortSHA(p.CommitID)),
		len(p.Comments),
		render(p.Body))
	for _, c := range comments {
		lines := strconv.Itoa(c.Line)
		if c.StartLine > 0 {
			lines = fmt.Sprintf("%d-%d", c.StartLine, c.Line)
		}
		fmt.Fprintf(&b, `<div class="box"><div class="box-h file">%s <span style="font-weight:400;color:#59636e">L%s</span></div>%s<div class="thread"><div class="who"><b>you</b> commented</div><div class="markdown-body">%s</div></div></div>`,
			html.EscapeString(c.Path), lines, hunkHTML(c, idx), renderComment(c, idx, render))
	}
	b.WriteString(`</main></body></html>`)
	return []byte(b.String()), nil
}
