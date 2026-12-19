package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nex-ovia/coderev/internal/pr/out/ghreview"
	"github.com/nex-ovia/coderev/internal/pr/out/preview"
)

// prRenderer builds the markdown renderer for preview; tests swap it for a fake.
var prRenderer = preview.GH

var cmdPR = &cobra.Command{
	Use:   "pr",
	Short: "Build and preview GitHub PR review payloads",
}

var cmdPRPayload = &cobra.Command{
	Use:   "payload <review.md> <diff> <commit_sha> <EVENT>",
	Short: "Build a GitHub review payload from review markdown; fails if any anchor is outside the diff",
	Args:  cobra.ExactArgs(4),
	RunE:  runPRPayload,
}

var cmdPRPreview = &cobra.Command{
	Use:   "preview <payload.json> <diff> <owner/repo> <out.html>",
	Short: "Render a review payload as a local HTML preview (nothing is posted)",
	Args:  cobra.ExactArgs(4),
	RunE:  runPRPreview,
}

func init() {
	cmdPR.AddCommand(cmdPRPayload, cmdPRPreview)
}

func runPRPayload(cmd *cobra.Command, args []string) error {
	md, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("reading review: %w", err)
	}
	df, err := os.Open(args[1])
	if err != nil {
		return fmt.Errorf("opening diff: %w", err)
	}
	defer df.Close()

	p, err := ghreview.Build(string(md), df, args[2], args[3])
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding payload: %w", err)
	}
	b = append(b, '\n')
	if _, err := cmd.OutOrStdout().Write(b); err != nil {
		return fmt.Errorf("writing payload: %w", err)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "ok comments=%d\n", len(p.Comments))
	return nil
}

func runPRPreview(cmd *cobra.Command, args []string) error {
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("reading payload: %w", err)
	}
	var p ghreview.Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("parsing payload: %w", err)
	}
	df, err := os.Open(args[1])
	if err != nil {
		return fmt.Errorf("opening diff: %w", err)
	}
	defer df.Close()

	html, err := preview.Page(p, df, args[2], prRenderer(args[2]))
	if err != nil {
		return err
	}
	if err := os.WriteFile(args[3], html, 0o644); err != nil {
		return fmt.Errorf("writing preview: %w", err)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "ok comments=%d out=%s\n", len(p.Comments), args[3])
	return nil
}
