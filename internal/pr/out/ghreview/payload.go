// Package ghreview turns a coderev review markdown file into a GitHub "create
// review" payload and rejects inline comments anchored outside the PR diff.
//
// Markdown format: a "<!-- body -->" section, then "<!-- comment <path> <line> -->"
// or "<!-- comment <path> <start>-<end> -->" sections. Text before the first
// marker is ignored.
package ghreview

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Comment is one inline review comment (GitHub REST shape).
type Comment struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"start_line,omitempty"`
	Side      string `json:"side"`
	StartSide string `json:"start_side,omitempty"`
	Body      string `json:"body"`
}

// Payload is the POST /repos/{o}/{r}/pulls/{n}/reviews request body.
type Payload struct {
	CommitID string    `json:"commit_id"`
	Event    string    `json:"event"`
	Body     string    `json:"body"`
	Comments []Comment `json:"comments"`
}

var (
	marker  = regexp.MustCompile(`^<!-- (body|comment (\S+) (\d+)(?:-(\d+))?) -->$`)
	fileHdr = regexp.MustCompile(`^\+\+\+ b/(.+)$`)
	hunkHdr = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)
)

// validEvents lists the review events GitHub accepts.
var validEvents = map[string]bool{"APPROVE": true, "REQUEST_CHANGES": true, "COMMENT": true}

// RightLines maps path -> set of new-side (RIGHT) line numbers visible in a unified diff.
func RightLines(diff io.Reader) (map[string]map[int]bool, error) {
	out := map[string]map[int]bool{}
	var cur string
	line := 0
	s := bufio.NewScanner(diff)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for s.Scan() {
		t := s.Text()
		if m := fileHdr.FindStringSubmatch(t); m != nil {
			cur = m[1]
			out[cur] = map[int]bool{}
			continue
		}
		if m := hunkHdr.FindStringSubmatch(t); m != nil {
			line, _ = strconv.Atoi(m[1])
			continue
		}
		if cur == "" || line == 0 || strings.HasPrefix(t, "-") || strings.HasPrefix(t, "\\") {
			continue
		}
		if strings.HasPrefix(t, "+") || strings.HasPrefix(t, " ") {
			out[cur][line] = true
			line++
		}
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("ghreview: read diff: %w", err)
	}
	return out, nil
}

// Build parses review markdown, checks every anchored line against the diff, and
// returns the review payload. event must be APPROVE, REQUEST_CHANGES or COMMENT,
// and commitID must be non-empty. If any anchors fall outside the diff, the error
// lists every bad anchor as "path:line".
func Build(md string, diff io.Reader, commitID, event string) (Payload, error) {
	if !validEvents[event] {
		return Payload{}, fmt.Errorf("ghreview: invalid event %q, want APPROVE, REQUEST_CHANGES or COMMENT", event)
	}
	if commitID == "" {
		return Payload{}, fmt.Errorf("ghreview: commitID is empty")
	}
	visible, err := RightLines(diff)
	if err != nil {
		return Payload{}, err
	}

	var body strings.Builder
	var cur *strings.Builder
	var bodies []*strings.Builder
	comments := []Comment{}
	var bad []string
	for _, l := range strings.Split(md, "\n") {
		m := marker.FindStringSubmatch(l)
		if m == nil {
			if cur != nil {
				cur.WriteString(l + "\n")
			}
			continue
		}
		if m[1] == "body" {
			cur = &body
			continue
		}
		start, _ := strconv.Atoi(m[3])
		c := Comment{Path: m[2], Line: start, Side: "RIGHT"}
		if m[4] != "" {
			c.Line, _ = strconv.Atoi(m[4])
			c.StartLine, c.StartSide = start, "RIGHT"
		}
		for n := start; n <= c.Line; n++ {
			if !visible[c.Path][n] {
				bad = append(bad, fmt.Sprintf("%s:%d", c.Path, n))
				break
			}
		}
		comments = append(comments, c)
		cur = &strings.Builder{}
		bodies = append(bodies, cur)
	}
	if len(bad) > 0 {
		return Payload{}, fmt.Errorf("anchors outside diff: %s", strings.Join(bad, ", "))
	}
	for i := range comments {
		comments[i].Body = strings.TrimSpace(bodies[i].String())
	}
	return Payload{
		CommitID: commitID,
		Event:    event,
		Body:     strings.TrimSpace(body.String()),
		Comments: comments,
	}, nil
}
