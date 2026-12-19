---
name: coderev-review
description: |
  PR review with coderev: graph, static rules and a full LLM pass, then verify every finding by running the code, dedupe against open review threads, build the GitHub review payload and open a local HTML preview. Posts only after you say "post". Use for "review PR <url>", "re-review", "show the preview" or "post the review".
---

# coderev-review

Run the same pipeline on every review. Don't skip steps, and don't hand-write the preview.

## Hard rules

- The preview is the local HTML file from `coderev pr preview`, opened in a browser. Never a hosted artifact, and never terminal markdown in its place.
- coderev runs first. Its LLM findings are leads, not facts: reproduce each one (a probe or a test) and drop the ones that don't reproduce.
- Never duplicate another reviewer's open thread. If their thread is still open, mention it in the body. If a reply says "fixed" but a case still fails, post a new thread that names their thread and shows the failing case.
- On every re-review, run the full LLM pass (merge-base to head). An incremental pass alone misses old code that nobody flagged, so the full pass always runs.
- Never claim an earlier thread exists unless it was **posted**. Drafts don't count.
- Post **only** when the user says "post". Before posting, re-check the head SHA. If it moved, rebuild from step 1.
- Every claim cites `file:line` or probe output.
- Full command output goes to `$T/*.log`. Bring back one summary line.
- **Never name the review tooling in posted text**, and never say that a model or a bot found the issue. Describe what you ran instead, for example "I ran the parser at this commit with `now = ...`".
- Write plain, specific text. No filler, no hype. No em or en dashes, straight quotes only.
- Skip `.md` files by default. Don't comment on them, list them in the table, or mention them in the body. The user can override this.

## Review format

- **Body:**
  - First review: open with one plain line on what the PR does well and the CI state.
  - Re-review: open with one plain line of thanks for the new commits, and say what's fixed and the CI state.
  - Then one line on what you ran and what still breaks.
  - Then this table:
    ```
    | # | Severity | File | What breaks |
    |---|---|---|---|
    | 1 | Important | `file.ts` | short, concrete failing case |
    | 2 | Nit | ... | ... |
    ```
- **Each inline comment:**
  - Say what's wrong in the first sentence.
  - Then a bullet list of the exact inputs you ran and what they gave: - "question" gives `["topic"]`.
  - Then why it matters (wrong count, 0 tickets, gate bypassed).
  - Then the fix. Use a ```` ```suggestion ```` block when the fix covers only the anchored lines, otherwise a short sentence or "Can we ...?".
- **Following up another reviewer's thread:** start with "Following up on <name>'s [<topic> thread](<html_url of their root comment>)."
- Before rendering, lint the draft. This must print nothing. The dash and quote characters are written as byte escapes so this file stays clean:
  ```
  LC_ALL=C grep -nE $'\xe2\x80[\x93\x94\x98\x99\x9c\x9d]|coderev|Claude|(^|[^A-Za-z])AI([^A-Za-z]|$)|LLM' $T/prN_review.md
  ```
- **Choosing the event:**
  - First review: `REQUEST_CHANGES` if anything is Important, otherwise `COMMENT` or `APPROVE`.
  - Extra findings while your `CHANGES_REQUESTED` review is still open: `COMMENT`.
  - When the user asks for "inline only", post with an empty body: `jq '.body=""'` on the payload.
- **Findings from another tool the user pastes in** (for example, another reviewer's JSON export): treat them like LLM findings. Run each one, dedupe it against the open threads, rewrite it in plain specific text, and drop any references you can't check, such as ticket IDs that aren't on the PR.

## Preflight (every run, before Setup)

```
for b in gh jq git coderev claude; do command -v $b >/dev/null || echo "missing $b"; done
```

`go` and `node` are only needed for probes in those languages. Check for them only when the PR needs them.

If anything prints, list what's missing and ask the user once before installing. Never install without a yes. Install output goes to `$T/preflight.log`.

| Missing | Install |
|---|---|
| `coderev` | This plugin's SessionStart hook installs it. If it's still missing, run `curl -fsSL https://raw.githubusercontent.com/nex-ovia/coderev/main/scripts/install.sh \| bash` or `brew install nex-ovia/tap/coderev` |
| `gh`, `jq`, `git`, `go`, `node` | Your package manager, for example `brew install gh jq git` |
| `claude` | `npm i -g @anthropic-ai/claude-code`. The LLM pass calls `claude -p` |

Rerun the check after installing. Continue only when it prints nothing.

## Setup

- `R=owner/repo`, `N=<pr>`, `T=$PWD/.tmp` (absolute, because later steps change directory). Create `$T`. When you're inside a git repo, also add `.tmp` to the repo's exclude file:
  ```
  mkdir -p "$T"
  if G=$(git rev-parse --git-common-dir 2>/dev/null); then mkdir -p "$G/info"; grep -qx '.tmp' "$G/info/exclude" 2>/dev/null || echo '.tmp' >> "$G/info/exclude"; fi
  ```
- **gh account:** Use whatever `gh auth status` shows. Set `GH_TOKEN` if the repo needs a different account.
- **Checkout of the PR head**, in a scratch directory outside your repo, fetched over HTTPS. You don't need an existing clone. Run the rest of the pipeline from `$D`:
  ```
  BASE=$(gh pr view $N -R $R --json baseRefName -q .baseRefName)
  D=$(mktemp -d)/prN; git init -q $D; cd $D
  git -c credential.helper='!gh auth git-credential' fetch https://github.com/$R.git pull/$N/head:prN-<short> $BASE:refs/remotes/origin/$BASE -f
  git checkout prN-<short>; MB=$(git merge-base origin/$BASE HEAD); HEAD_SHA=$(git rev-parse HEAD)
  ```
  For JS repos, symlink `node_modules` from a local checkout if there is one. Otherwise run `npm ci --ignore-scripts > $T/prN_npm.log 2>&1`. Probe with `npx tsx probe.ts`, and delete every probe afterwards.
- **LLM config:** in the checkout, `.coderev/tool_config.toml` needs these keys under `[llm]`:
  ```
  [llm]
  enabled = true
  provider = "cli"
  cli_command = "claude -p"
  ```
  If the repo already has `.coderev/tool_config.toml`, keep its other settings and set only these three keys.

## Pipeline

1. `coderev graph .`
2. `coderev . --diff $MB --pr $N --repo $R --output $T/prN_coderev_static.md`
   - Flag only the blockers and majors on lines **this PR changed**.
   - Pre-existing length rules and untouched `package.json` advisories go in one sentence in the body.
3. LLM pass. **Always run the full pass**: `coderev review . --diff $MB --pr $N --repo $R --output $T/prN_coderev_llm_full.md`
   - On a re-review, also run the incremental pass: `coderev review . --diff <last reviewed SHA> --pr $N --repo $R --output $T/prN_coderev_llm_inc.md`. Use it only to see what's fixed. It doesn't replace the full pass, because code from earlier rounds that nobody flagged is still unreviewed.
4. Verify every LLM claim (see Hard rules). Also run `gh pr checks $N -R $R`.
   - Write `$T/prN_triage.log` with one line per finding from both passes, marked `posted <path:line>`, `merged into <path:line>`, or `dropped: <reason>`. Nothing gets dropped silently. Check that the count matches the findings before you write the draft.
   - Then probe the boundaries on every changed file, not just the area the author touched this round:
     - **Limits and parsers:** values over the cap, just under it, ranges across a year boundary, and every date and number form the code accepts.
     - **New columns or fields:** what happens to rows written before the change (fallbacks, labels, comparisons).
     - **Retries and loops:** whether they run on the production request path, and whether metrics and costs count every attempt.
     - **Sanitizers and filters:** whether they also run on model output, and whether they can hide a fabricated claim from a check.
5. Dedupe:
   ```
   gh api --paginate repos/$R/pulls/$N/comments -q '.[]|"\(.user.login)\t\(.path):\(.line // .original_line)\t\(.body[0:160])"' > $T/prN_existing_inline.log
   ```
   - Also read `gh api repos/$R/pulls/$N/reviews` for review bodies.
   - Use the GraphQL `reviewThreads` field (`isResolved`, `isOutdated`) to see which threads are still open. On a re-review, rerun the failing cases from your own open threads. List the ones that are now fixed, and offer to resolve them with the `resolveReviewThread` mutation.
6. Full diff: `git diff -U3 $MB..HEAD > $T/prN_full.diff`
7. Write `$T/prN_review.md` in marker format:
   ```
   <!-- body -->
   Opener + severity table, as in "Review format" (no tool names).
   <!-- comment path/to/file.ts 42 -->
   One finding: the failing input/output (a table works well), why it matters, the suggested fix, the test to add.
   <!-- comment path/to/file.ts 40-45 -->
   ...
   ```
   - Anchors must be lines on the RIGHT side of `prN_full.diff`.
   - Write the text as plain, specific language, per Hard rules.
8. `coderev pr payload $T/prN_review.md $T/prN_full.diff $HEAD_SHA <EVENT> > $T/prN_payload.json`
   - `<EVENT>` is `REQUEST_CHANGES`, `COMMENT` or `APPROVE`.
   - This fails if an anchor is outside the diff. Fix the anchor; don't move the finding into the body.
9. `coderev pr preview $T/prN_payload.json $T/prN_full.diff $R $T/prN_review_preview.html`, then open it: `open` on macOS, `xdg-open` on Linux.
10. Report back in a few lines: the head SHA, the event, the number of comments, a one-line summary per thread, and the preview path. Then wait.

## Post (only on "post")

```
[ "$(gh pr view $N -R $R --json headRefOid -q .headRefOid)" = "$HEAD_SHA" ] && gh api repos/$R/pulls/$N/reviews --input $T/prN_payload.json -q .html_url
```

If the head moved, go back to step 1 and don't post.
