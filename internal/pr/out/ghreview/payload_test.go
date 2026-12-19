package ghreview

import (
	"encoding/json"
	"strings"
	"testing"
)

// diffA: a.go new side is 10 (ctx), 11 (added), 12 (added), 13 (ctx).
const diffA = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -9,2 +10,4 @@
 ctx10
+add11
+add12
 ctx13
`

// diffMulti: a.go new side is only 9 (line 10 was deleted); b.go new side is 1-2.
const diffMulti = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -9,2 +9,1 @@
 keep9
-gone10
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1,1 +1,2 @@
 x1
+y2
`

const testCommit = "abc123"

func TestBuild(t *testing.T) {
	cases := []struct {
		name    string
		md      string
		diff    string
		commit  string
		event   string
		wantErr []string
		check   func(*testing.T, Payload)
	}{
		{
			name:   "single-line comment on added line",
			md:     "<!-- comment a.go 11 -->\nnice\n",
			diff:   diffA,
			commit: testCommit,
			event:  "COMMENT",
			check: func(t *testing.T, p Payload) {
				if len(p.Comments) != 1 {
					t.Fatalf("comments = %d, want 1", len(p.Comments))
				}
				want := Comment{Path: "a.go", Line: 11, Side: "RIGHT", Body: "nice"}
				if p.Comments[0] != want {
					t.Errorf("comment = %+v, want %+v", p.Comments[0], want)
				}
			},
		},
		{
			name:   "range 10-12 fully inside hunk",
			md:     "<!-- comment a.go 10-12 -->\nrange\n",
			diff:   diffA,
			commit: testCommit,
			event:  "COMMENT",
			check: func(t *testing.T, p Payload) {
				if len(p.Comments) != 1 {
					t.Fatalf("comments = %d, want 1", len(p.Comments))
				}
				c := p.Comments[0]
				if c.StartLine != 10 || c.Line != 12 || c.StartSide != "RIGHT" || c.Side != "RIGHT" {
					t.Errorf("range = %+v, want StartLine 10, Line 12, StartSide RIGHT", c)
				}
			},
		},
		{
			name:    "anchor on deleted-only line",
			md:      "<!-- comment a.go 10 -->\nx\n",
			diff:    diffMulti,
			commit:  testCommit,
			event:   "COMMENT",
			wantErr: []string{"a.go:10"},
		},
		{
			name:    "two bad anchors in different files",
			md:      "<!-- comment a.go 10 -->\nx\n<!-- comment b.go 3 -->\ny\n",
			diff:    diffMulti,
			commit:  testCommit,
			event:   "COMMENT",
			wantErr: []string{"a.go:10", "b.go:3", "anchors outside diff: a.go:10, b.go:3"},
		},
		{
			name:   "two files in one diff both accepted",
			md:     "<!-- comment a.go 9 -->\nA\n<!-- comment b.go 2 -->\nB\n",
			diff:   diffMulti,
			commit: testCommit,
			event:  "COMMENT",
			check: func(t *testing.T, p Payload) {
				if len(p.Comments) != 2 {
					t.Fatalf("comments = %d, want 2", len(p.Comments))
				}
				if p.Comments[0].Path != "a.go" || p.Comments[1].Path != "b.go" {
					t.Errorf("paths = %q, %q, want a.go, b.go", p.Comments[0].Path, p.Comments[1].Path)
				}
			},
		},
		{
			name:   "context lines are anchorable",
			md:     "<!-- comment a.go 10 -->\nctx\n<!-- comment a.go 13 -->\nctx\n",
			diff:   diffA,
			commit: testCommit,
			event:  "COMMENT",
			check: func(t *testing.T, p Payload) {
				if len(p.Comments) != 2 {
					t.Fatalf("comments = %d, want 2", len(p.Comments))
				}
			},
		},
		{
			name:    "invalid event LGTM rejected",
			md:      "<!-- comment a.go 11 -->\nx\n",
			diff:    diffA,
			commit:  testCommit,
			event:   "LGTM",
			wantErr: []string{"LGTM"},
		},
		{
			name:    "empty commitID rejected",
			md:      "<!-- comment a.go 11 -->\nx\n",
			diff:    diffA,
			commit:  "",
			event:   "COMMENT",
			wantErr: []string{"commitID"},
		},
		{
			name:   "body trimmed and preamble dropped",
			md:     "preamble junk\n<!-- body -->\n\n  Overall looks good.  \n\n<!-- comment a.go 11 -->\n\n  nit  \n",
			diff:   diffA,
			commit: testCommit,
			event:  "COMMENT",
			check: func(t *testing.T, p Payload) {
				if p.Body != "Overall looks good." {
					t.Errorf("Body = %q, want %q", p.Body, "Overall looks good.")
				}
				if len(p.Comments) != 1 || p.Comments[0].Body != "nit" {
					t.Errorf("comments = %+v, want one comment with body %q", p.Comments, "nit")
				}
			},
		},
		{
			name:   "payload with no comments marshals empty array",
			md:     "<!-- body -->\nsummary\n",
			diff:   diffA,
			commit: testCommit,
			event:  "COMMENT",
			check: func(t *testing.T, p Payload) {
				b, err := json.Marshal(p)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				if !strings.Contains(string(b), `"comments":[]`) {
					t.Errorf("JSON = %s, want it to contain \"comments\":[]", b)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Build(tc.md, strings.NewReader(tc.diff), tc.commit, tc.event)
			if len(tc.wantErr) > 0 {
				if err == nil {
					t.Fatalf("Build() error = nil, want error containing %q", tc.wantErr)
				}
				for _, w := range tc.wantErr {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("error %q does not contain %q", err.Error(), w)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			if tc.check != nil {
				tc.check(t, p)
			}
		})
	}
}
