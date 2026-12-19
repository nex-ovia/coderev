package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nex-ovia/coderev/internal/pr/out/ghreview"
	"github.com/nex-ovia/coderev/internal/pr/out/preview"
)

// prDiff adds line 2 ("y2") to a.go, so new-side line 2 is anchorable.
const prDiff = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,1 +1,2 @@
 x1
+y2
`

func runPRCmd(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errBuf bytes.Buffer
	cmdPR.SetArgs(args)
	cmdPR.SetOut(&out)
	cmdPR.SetErr(&errBuf)
	err = cmdPR.Execute()
	return out.String(), errBuf.String(), err
}

func TestPRPayload(t *testing.T) {
	dir := t.TempDir()
	diffPath := filepath.Join(dir, "pr.diff")
	mdPath := filepath.Join(dir, "review.md")
	if err := os.WriteFile(diffPath, []byte(prDiff), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mdPath, []byte("<!-- comment a.go 2 -->\nnice\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runPRCmd(t, "payload", mdPath, diffPath, "abc123", "COMMENT")
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	var p ghreview.Payload
	if err := json.Unmarshal([]byte(stdout), &p); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
	if p.Event != "COMMENT" {
		t.Errorf("event = %q, want COMMENT", p.Event)
	}
	if len(p.Comments) != 1 {
		t.Errorf("comments = %d, want 1", len(p.Comments))
	}
	if !strings.Contains(stderr, "ok comments=1") {
		t.Errorf("stderr = %q, want it to contain \"ok comments=1\"", stderr)
	}
}

func TestPRPayloadOutsideDiff(t *testing.T) {
	dir := t.TempDir()
	diffPath := filepath.Join(dir, "pr.diff")
	mdPath := filepath.Join(dir, "review.md")
	if err := os.WriteFile(diffPath, []byte(prDiff), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mdPath, []byte("<!-- comment a.go 99 -->\nbad\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := runPRCmd(t, "payload", mdPath, diffPath, "abc123", "COMMENT")
	if err == nil || !strings.Contains(err.Error(), "outside diff") {
		t.Fatalf("err = %v, want error containing \"outside diff\"", err)
	}
}

func TestPRPreview(t *testing.T) {
	dir := t.TempDir()
	diffPath := filepath.Join(dir, "pr.diff")
	payloadPath := filepath.Join(dir, "payload.json")
	outPath := filepath.Join(dir, "out.html")
	if err := os.WriteFile(diffPath, []byte(prDiff), 0o644); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(ghreview.Payload{
		Event:    "COMMENT",
		Comments: []ghreview.Comment{{Path: "a.go", Line: 2, Side: "RIGHT", Body: "rename y2 please"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payloadPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	orig := prRenderer
	t.Cleanup(func() { prRenderer = orig })
	prRenderer = func(string) preview.Renderer {
		return func(md string) string { return "<p>" + md + "</p>" }
	}

	_, stderr, err := runPRCmd(t, "preview", payloadPath, diffPath, "nex-ovia/coderev", outPath)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	html, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("out.html not written: %v", err)
	}
	for _, want := range []string{"rename y2 please", "review preview (not posted)"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("out.html missing %q", want)
		}
	}
	if !strings.Contains(stderr, "ok comments=1") {
		t.Errorf("stderr = %q, want it to contain \"ok comments=1\"", stderr)
	}
}
