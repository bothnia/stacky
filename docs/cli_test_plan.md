# Stacky CLI Comprehensive Test Plan

## Objectives
- Exercise every implemented Stacky CLI command and flag to catch regressions before a release.
- Validate integration points with Git, GitHub (`gh` CLI), and Stacky configuration/state files.
- Capture edge cases (empty stacks, unsynced branches, conflicts, non-interactive shells) that historically cause issues.
- Provide guidance for automating the scenarios as a reusable harness (e.g., bash + BATS, pytest, or Go integration tests).

## Test Environment and Tooling
1. **System prerequisites**
   - Git ≥ 2.39 with `user.name` and `user.email` configured.
   - GitHub CLI (`gh`) configured against a test account or replaced with a hermetic stub that implements the commands used in [`internal/githubcli`](../internal/githubcli/client.go).
   - Go toolchain (for compiling Stacky) and Python ≥3.10 if legacy scripts are leveraged. When the Go toolchain cannot auto-
     download Go 1.25 (e.g., due to lack of network access), export `GOTOOLCHAIN=local` and either supply a prebuilt Stacky
     binary via the `STACKY_BIN` environment variable or install Go 1.25 manually before running the harness script.
   - Utilities for driving interactive flows (e.g., `expect`, `script`, or `go test` with pseudo-terminals).
2. **Repository fixtures**
   - Create a bare repository to serve as `origin`.
   - Clone twice: one working copy for exercising commands, another as a peer repo to simulate collaborators when testing update and conflict paths.
   - Populate the repo with an initial commit on `main`, then create a three-branch stack (`feature/a` → `feature/b` → `feature/c`) with representative files.
   - Set up a `.stackyconfig` in both `$HOME` and repo root to toggle flags (e.g., `skip_confirm`, `use_merge`, `use_force_push`).
   - Ensure Stacky state file path (`$HOME/.stacky.state`) is writable and cleared between runs.
3. **Automation scaffolding**
   - Wrap each scenario in an idempotent script that resets the git repo to a known state before the test (soft reset + hard checkout of saved commit hashes works well).
   - Capture command stdout/stderr and exit codes for assertions; prefer golden files for long outputs like `info` trees and push plans.
   - GitHub-backed scenarios require valid authentication for `github.com`. Export `GH_TOKEN=<token>` (or otherwise configure go-gh) and set `STACKY_ENABLE_GITHUB_TESTS=1` before running [`scripts/run_cli_test_plan.sh`](../scripts/run_cli_test_plan.sh) to exercise them; the harness automatically skips those steps when credentials are absent.

## Global CLI Sanity Checks
1. `stacky --help` prints top-level usage and lists every command defined in [`cmd/root.go`](../cmd/root.go).
2. Validate persistent flags:
   - `--log-level` accepts `critical,error,warn,warning,info,debug`; invalid values should exit with an error.
   - `--color` toggles rendering: compare outputs for `always`, `auto`, and `never` using the same stack tree.
   - `--remote-name/-r` defaults to `origin` and rejects empty strings.
3. Run each command with `--help` to ensure flag documentation matches expectations (compare to files in `cmd/`).

## Baseline Workflow Scenario
Use the prepared three-branch stack as the default playground and run the following suites in order, resetting state as needed.

### 1. Stack Visualization Commands
- `stacky info` with and without `--pr`; the `--pr` variation requires GitHub tests to be enabled so PR metadata can be fetched.
- `stacky stack info`, `stacky upstack info`, and `stacky downstack info` (plus aliases `s`, `us`, `ds`) on each branch in the stack to confirm scope filtering.
- `stacky log` to verify it respects merge vs rebase history depending on `use_merge` config.

### 2. Navigation Commands
- `stacky up` / `stacky down` when a parent/child exists; verify the printed branch and working tree checkout.
- Error handling when already at the top/bottom (expect failure message from [`internal/engine/navigation.go`](../internal/engine/navigation.go)).
- `stacky branch up/down` aliases behave identically.

### 3. Branch Creation and Selection
- `stacky branch new <name>` on top of the current branch; confirm upstream tracking and new branch placement in the stack graph.
- `stacky branch commit <name>` using `--add-all`, `--message`, `--allow-empty`, and `--no-verify` to mirror the common "create branch and publish staged changes" workflow (amend/no-edit paths are exercised in the standalone `stacky commit` suite below).
- `stacky branch checkout [<name>]` interactive selection: drive the prompt both by numeric index and by branch name, and assert that selecting a branch outside the active stack fails with the expected error.
- `stacky checkout` (root alias), `stacky sco` (stack-restricted), and `stacky branch` aliases (`b d`, `b u`) to cover the alternate entry points wired through [`cmd/aliases.go`](../cmd/aliases.go) and [`cmd/stack.go`](../cmd/stack.go).

### 4. Commit and Amend Commands
- `stacky commit` smoke tests mirroring the flag matrix above; ensure `git status` is clean afterwards and commit messages/options match expectations.
- `stacky amend` appends staged changes to the previous commit and skips editor prompts; verify `--no-verify` bypasses hooks.
- Negative case: invoking `stacky commit` without staged files should fail unless `--allow-empty` is set.

### 5. Push Planning and Execution
For each push surface (`stack`, `upstack`, `downstack`, and the root `push` alias):
- Validate rendered plans with different branch states: all synced, local ahead, remote missing, and unsynced parent (should abort per [`internal/engine/push.go`](../internal/engine/push.go)).
- Exercise confirmation flow: explicit confirmation (`--force`), non-interactive stdin rejection, and bypass via config `skip_confirm=true`.
- `--no-pr` runs cover the default test harness execution. When GitHub tests are enabled, re-run without `--no-pr` to confirm PR planning and mutation succeed with live credentials.
- Remote override via `--remote-name` on subcommands and the persistent `-r/--remote-name` flag on the root alias (validated using an additional remote).

### 6. Sync and Conflict Handling
- `stacky stack sync`, `stacky upstack sync`, `stacky downstack sync`, and alias `stacky sync` across different branches.
- Create conflicting changes between stack levels to force `git rebase` or `git merge` (toggle `use_merge` config). When conflicts arise:
  - Ensure Stacky pauses with instructions and records state.
  - Resolve conflicts manually, continue the git operation, then run `stacky continue` to confirm it returns to the saved branch and clears state.
  - Attempt `stacky continue` with no state and with unsupported state (sync/fold) to cover error paths in [`internal/engine/engine.go`](../internal/engine/engine.go).

### 7. Fold Operations
- Fold a middle branch successfully (cherry-pick path) with and without `--allow-empty` when resulting commits would be empty.
- Attempt to fold the stack bottom or an out-of-sync branch to trigger validation errors.
- Verify descendants are reparented correctly in the stack graph and git history.

### 8. Update Workflow
- Mark one or more bottom branches as merged by advancing the bare `origin` repo, then run `stacky update` (with and without `--force`). Confirm it fast-forwards local branches or reports missing remote references per [`internal/engine/engine.go`](../internal/engine/engine.go).
- Validate message when no bottom branches exist.

### 9. GitHub Inbox and PR Metadata
- With GitHub tests enabled, run `stacky inbox` in wide and `--compact` modes against canned data (or a sandbox repo) and compare formatting and ordering (newest first per [`cmd/github.go`](../cmd/github.go)).
- Confirm behavior when no PRs are returned.
- Since `stacky prs` is not yet implemented, assert it exits with the "not implemented" error from `cmd.github`.

### 10. Import, Adopt, Land, and Upstack Extensions
- Confirm `stacky import`, `stacky adopt`, `stacky land`, `stacky upstack onto`, and `stacky upstack as` all short-circuit with the "not implemented" messages defined in the corresponding command constructors.

### 11. Aliases and Abbreviations
- Validate short forms listed in [`README.md`](../README.md) and command files (e.g., `stacky b u`, `stacky b d`, `stacky s co`, `stacky sco`, `stacky ds push`).
- Ensure help text for aliases references the canonical command.

### 12. Error Handling and Edge Cases
- Run commands from outside a git repository to confirm the engine reports an informative error.
- Simulate non-interactive stdin (pipe / redirect) to ensure commands that require TTY (push confirmation) reject and suggest `--force`.
- Validate behavior with very large stacks (≥20 branches) to catch performance or formatting regressions in `info` rendering.

## Regression Checklist Before Release
- [ ] Execute the scripted suites above (or corresponding automated harness) on macOS and Linux.
- [ ] Run `go test ./...` to ensure unit/integration coverage stays green.
- [ ] Verify binaries compiled with Bazel/Pip deliver identical behaviors for a smoke subset (info, commit, push plan).
- [ ] Audit `gh` API quota usage during the tests to keep within CI limits.
- [ ] Capture command transcripts and diffs for review when unexpected failures occur.

## Future Enhancements
- Automate GitHub interactions via a mock HTTP server to avoid shelling out to `gh`.
- Expand coverage to Windows shells once Stacky officially supports them.
- Integrate the harness with CI to run nightly on the default branch and on release candidates.
