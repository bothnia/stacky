#!/usr/bin/env bash
set -euo pipefail

# Comprehensive Stacky CLI test harness implementing docs/cli_test_plan.md.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

ORIGINAL_PATH="$PATH"
STACKY_BIN_DEFAULT="$ROOT_DIR/bin/stacky"
STACKY_BIN="${STACKY_BIN:-$STACKY_BIN_DEFAULT}"

HARNESS_TMP=""
STACKY_HOME=""
WORK_TREE=""
PEER_TREE=""
BARE_REPO=""
GH_STUB_DIR=""
GH_LOG=""
STATE_FILE=""

BRANCHES=(main feature/a feature/b feature/c)
BASE_COMMITS_FILE=""
GH_REPO_SLUG="acme/stacky-fixture"
STACKY_RUN_GITHUB=0
if [[ "${STACKY_ENABLE_GITHUB_TESTS:-0}" == "1" ]]; then
  STACKY_RUN_GITHUB=1
elif [[ -n "${GH_TOKEN:-}" ]]; then
  STACKY_RUN_GITHUB=1
fi

write_stacky_config_file() {
  local dest="$1"
  local skip="${2:-false}"
  local compact="${3:-false}"
  local use_merge="${4:-false}"
  local use_force="${5:-true}"
  cat >"$dest" <<CFG
[UI]
skip_confirm = $skip
compact_pr_display = $compact

[GIT]
use_merge = $use_merge
use_force_push = $use_force
CFG
}

log() {
  printf '\n[%s] %s\n' "$(date +%Y-%m-%dT%H:%M:%S%z)" "$*"
}

fail() {
  printf '\nERROR: %s\n' "$*" >&2
  exit 1
}

require_command() {
  local cmd="$1"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    fail "Required command '$cmd' not found in PATH"
  fi
}

cleanup() {
  if [[ -n "$HARNESS_TMP" && -d "$HARNESS_TMP" ]]; then
    rm -rf "$HARNESS_TMP"
  fi
}
trap cleanup EXIT

run_git() {
  git -C "$WORK_TREE" "$@"
}

ensure_alt_remote() {
  if run_git remote get-url alt >/dev/null 2>&1; then
    return
  fi
  run_git remote add alt "$BARE_REPO" >/dev/null
  run_git fetch alt >/dev/null
}

cleanup_alt_remote() {
  if run_git remote get-url alt >/dev/null 2>&1; then
    run_git remote remove alt >/dev/null
  fi
}

STACKY_LAST_OUTPUT=""
STACKY_LAST_STATUS=0

run_stacky_cmd() {
  local use_input=0
  local input=""
  if [[ "${1-}" == "--with-input" ]]; then
    use_input=1
    input="$2"
    shift 2
  fi
  local -a args=("$@")
  pushd "$WORK_TREE" >/dev/null 2>&1
  if [[ $use_input -eq 1 ]]; then
    STACKY_LAST_OUTPUT=$(env HOME="$STACKY_HOME" PATH="$GH_STUB_DIR:$ORIGINAL_PATH" GH_LOG="$GH_LOG" GH_REPO="$GH_REPO_SLUG" "$STACKY_BIN" "${args[@]}" 2>&1 <<<"$input")
    STACKY_LAST_STATUS=$?
  else
    STACKY_LAST_OUTPUT=$(env HOME="$STACKY_HOME" PATH="$GH_STUB_DIR:$ORIGINAL_PATH" GH_LOG="$GH_LOG" GH_REPO="$GH_REPO_SLUG" "$STACKY_BIN" "${args[@]}" 2>&1)
    STACKY_LAST_STATUS=$?
  fi
  popd >/dev/null 2>&1
  return $STACKY_LAST_STATUS
}

run_stacky_global() {
  local -a args=("$@")
  STACKY_LAST_OUTPUT=$(env HOME="$STACKY_HOME" PATH="$GH_STUB_DIR:$ORIGINAL_PATH" GH_LOG="$GH_LOG" GH_REPO="$GH_REPO_SLUG" "$STACKY_BIN" "${args[@]}" 2>&1)
  STACKY_LAST_STATUS=$?
  return $STACKY_LAST_STATUS
}

expect_success() {
  if ! run_stacky_cmd "$@"; then
    printf '%s\n' "$STACKY_LAST_OUTPUT"
    fail "Command '${*}' expected to succeed"
  fi
}

expect_failure() {
  if run_stacky_cmd "$@"; then
    printf '%s\n' "$STACKY_LAST_OUTPUT"
    fail "Command '${*}' expected to fail"
  fi
}

assert_contains() {
  local haystack="$1"
  local needle="$2"
  local message="${3:-Missing expected text '$needle'}"
  if [[ "$haystack" != *"$needle"* ]]; then
    fail "$message"
  fi
}

assert_not_contains() {
  local haystack="$1"
  local needle="$2"
  local message="${3:-Unexpected text '$needle' present}"
  if [[ "$haystack" == *"$needle"* ]]; then
    fail "$message"
  fi
}

reset_state_file() {
  : >"$STATE_FILE"
}

apply_merge_config() {
  run_git config branch.feature/a.merge refs/heads/main >/dev/null
  run_git config branch.feature/b.merge refs/heads/feature/a >/dev/null
  run_git config branch.feature/c.merge refs/heads/feature/b >/dev/null
}

record_base_commits() {
  if [[ -z "$BASE_COMMITS_FILE" ]]; then
    fail "BASE_COMMITS_FILE not initialised"
  fi
  : >"$BASE_COMMITS_FILE"
  for branch in "${BRANCHES[@]}"; do
    local commit
    commit=$(run_git rev-parse "$branch")
    printf '%s %s\n' "$branch" "$commit" >>"$BASE_COMMITS_FILE"
  done
}

base_commit_for() {
  local branch="$1"
  if [[ -z "$BASE_COMMITS_FILE" || ! -f "$BASE_COMMITS_FILE" ]]; then
    fail "Base commit information unavailable"
  fi
  local commit
  commit=$(awk -v target="$branch" '$1 == target { print $2 }' "$BASE_COMMITS_FILE")
  if [[ -z "$commit" ]]; then
    fail "Base commit for branch '$branch' not recorded"
  fi
  printf '%s' "$commit"
}

reset_repo_state() {
  log "Resetting repository to baseline"
  for branch in "${BRANCHES[@]}"; do
    run_git checkout -q "$branch"
    local commit
    commit=$(base_commit_for "$branch")
    run_git reset -q --hard "$commit"
    run_git clean -fdx >/dev/null
    run_git push -f origin "$branch" >/dev/null
  done
  run_git checkout -q feature/c
  apply_merge_config
  reset_state_file
  write_stacky_config_file "$STACKY_HOME/.stackyconfig" false false false true
  write_stacky_config_file "$WORK_TREE/.stackyconfig" false false false true
  : >"$GH_LOG"
}

setup_environment() {
  log "Validating prerequisites"
  require_command git
  local have_go=0
  if command -v go >/dev/null 2>&1; then
    have_go=1
  fi
  require_command mktemp

  mkdir -p "$(dirname "$STACKY_BIN")"
  if [[ $have_go -eq 1 ]]; then
    log "Building stacky binary at $STACKY_BIN"
    local go_cache_tmp=""
    if [[ -z "${GOMODCACHE:-}" ]]; then
      go_cache_tmp=$(mktemp -d)
      export GOMODCACHE="$go_cache_tmp"
      export GOPATH="$go_cache_tmp"
    fi
    if ! GOTOOLCHAIN="${GOTOOLCHAIN:-local}" GOFLAGS="${GOFLAGS:-}" go build -o "$STACKY_BIN" .; then
      log "Go build failed; reusing existing binary"
    fi
    if [[ -n "$go_cache_tmp" ]]; then
      rm -rf "$go_cache_tmp"
      unset GOMODCACHE
      unset GOPATH
    fi
  fi

  if [[ ! -x "$STACKY_BIN" ]]; then
    if [[ $have_go -eq 1 ]]; then
      local detected_version
      detected_version=$(go version 2>/dev/null | awk '{print $3}')
      if [[ -z "$detected_version" ]]; then
        detected_version=$(go env GOVERSION 2>/dev/null)
      fi
      if [[ -n "$detected_version" ]]; then
        log "Detected Go toolchain '$detected_version'. Install Go 1.25+ or provide STACKY_BIN pointing to a prebuilt binary."
      fi
    fi
    fail "Stacky binary missing; build failed and no existing binary available"
  fi

  HARNESS_TMP=$(mktemp -d)
  STACKY_HOME="$HARNESS_TMP/home"
  WORK_TREE="$HARNESS_TMP/work"
  PEER_TREE="$HARNESS_TMP/peer"
  BARE_REPO="$HARNESS_TMP/origin.git"
  GH_STUB_DIR="$HARNESS_TMP/gh"
  GH_LOG="$HARNESS_TMP/gh_invocations.log"
  STATE_FILE="$STACKY_HOME/.stacky.state"
  BASE_COMMITS_FILE="$HARNESS_TMP/base_commits"

  mkdir -p "$STACKY_HOME" "$GH_STUB_DIR"
  touch "$STATE_FILE"

  write_stacky_config_file "$STACKY_HOME/.stackyconfig" false false false true

  cat >"$GH_STUB_DIR/gh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
if [[ -z "${GH_LOG:-}" ]]; then
  echo "GH_LOG environment variable must be set" >&2
  exit 1
fi
printf '%s %s\n' "$(date +%s)" "gh $*" >>"${GH_LOG}"
if [[ "$#" -ge 2 && "$1" == "pr" && "$2" == "list" ]]; then
  cat <<'JSON'
[
  {
    "id": "P1",
    "number": 1,
    "state": "OPEN",
    "url": "https://example.com/pr/1",
    "title": "Feature A",
    "baseRefName": "main",
    "headRefName": "feature/a",
    "mergeable": "MERGEABLE",
    "updatedAt": "2024-01-01T00:00:00Z",
    "createdAt": "2024-01-01T00:00:00Z",
    "reviewDecision": "REVIEW_REQUIRED",
    "isDraft": false,
    "author": {"login": "alice"},
    "reviewRequests": [{"login": "bob"}]
  },
  {
    "id": "P2",
    "number": 2,
    "state": "OPEN",
    "url": "https://example.com/pr/2",
    "title": "Feature B",
    "baseRefName": "main",
    "headRefName": "feature/b",
    "mergeable": "CONFLICTING",
    "updatedAt": "2024-01-02T00:00:00Z",
    "createdAt": "2024-01-02T00:00:00Z",
    "reviewDecision": "APPROVED",
    "isDraft": false,
    "author": {"login": "alice"},
    "reviewRequests": []
  }
]
JSON
  exit 0
fi
if [[ "$#" -ge 2 && "$1" == "pr" && ("$2" == "create" || "$2" == "edit") ]]; then
  exit 0
fi
# Default behaviour: succeed silently
exit 0
STUB
  chmod +x "$GH_STUB_DIR/gh"

  log "Initialising git fixtures"
  git init --bare "$BARE_REPO" >/dev/null
  git clone "$BARE_REPO" "$WORK_TREE" >/dev/null
  git -C "$WORK_TREE" config user.name "Stacky Tester"
  git -C "$WORK_TREE" config user.email "stacky@example.com"

  cat >"$WORK_TREE/README.md" <<'DOC'
# Stacky CLI Harness Fixture
DOC
  echo "base" >"$WORK_TREE/shared.txt"
  echo "base" >"$WORK_TREE/conflict.txt"
  git -C "$WORK_TREE" add README.md shared.txt conflict.txt
  git -C "$WORK_TREE" commit -m "Initial commit" >/dev/null
  git -C "$WORK_TREE" branch -M main
  git -C "$WORK_TREE" push -u origin main >/dev/null

  write_stacky_config_file "$WORK_TREE/.stackyconfig" false false false true
  git -C "$WORK_TREE" add .stackyconfig
  git -C "$WORK_TREE" commit -m "Add repo stacky config" >/dev/null
  git -C "$WORK_TREE" push >/dev/null

  # Build baseline stack using stacky commands
  expect_success branch new feature/a
  printf 'base\nfeature a change\n' >"$WORK_TREE/shared.txt"
  git -C "$WORK_TREE" commit -am "Update shared for A" >/dev/null
  git -C "$WORK_TREE" push -u origin feature/a >/dev/null

  expect_success branch new feature/b
  printf 'base\nfeature a change\nfeature b change\n' >"$WORK_TREE/shared.txt"
  git -C "$WORK_TREE" commit -am "Update shared for B" >/dev/null
  git -C "$WORK_TREE" push -u origin feature/b >/dev/null

  expect_success branch new feature/c
  echo "feature c file" >"$WORK_TREE/feature_c.txt"
  git -C "$WORK_TREE" add feature_c.txt
  git -C "$WORK_TREE" commit -m "Add feature C file" >/dev/null
  git -C "$WORK_TREE" push -u origin feature/c >/dev/null

  apply_merge_config
  record_base_commits

  git clone "$BARE_REPO" "$PEER_TREE" >/dev/null
  git -C "$PEER_TREE" config user.name "Peer Tester"
  git -C "$PEER_TREE" config user.email "peer@example.com"

  if [[ $STACKY_RUN_GITHUB -ne 1 ]]; then
    log "GitHub-dependent scenarios disabled; set STACKY_ENABLE_GITHUB_TESTS=1 and GH_TOKEN to enable"
  fi
}

# ----------------------- Tests ---------------------------------------------

test_global_cli() {
  log "Running global CLI sanity checks"
  if ! run_stacky_global --help; then
    printf '%s\n' "$STACKY_LAST_OUTPUT"
    fail "stacky --help failed"
  fi
  assert_contains "$STACKY_LAST_OUTPUT" "Manage stacks of git branches"

  expect_success --log-level debug info
  assert_contains "$STACKY_LAST_OUTPUT" "feature/c"

  expect_failure --log-level invalid info
  assert_contains "$STACKY_LAST_OUTPUT" "unsupported log level"

  expect_success --color never info
  assert_not_contains "$STACKY_LAST_OUTPUT" $'\033' "Color escape should be absent when color=never"

  expect_success --color always info
  assert_contains "$STACKY_LAST_OUTPUT" $'\033' "Expected ANSI escape sequences when color=always"

  expect_failure --remote-name "" info
  assert_contains "$STACKY_LAST_OUTPUT" "remote name must not be empty"

  local cmds=(info log commit amend continue branch stack upstack downstack update import adopt land push sync checkout sco inbox prs fold)
  for cmd in "${cmds[@]}"; do
    if ! run_stacky_cmd "$cmd" --help; then
      printf '%s\n' "$STACKY_LAST_OUTPUT"
      fail "stacky $cmd --help failed"
    fi
    assert_contains "$STACKY_LAST_OUTPUT" "help for" "Help text missing for $cmd"
  done
}

ensure_branch() {
  local branch="$1"
  run_git checkout -q "$branch"
}

test_visualization_commands() {
  log "Testing stack visualization commands"
  reset_repo_state
  ensure_branch feature/c

  expect_success info
  assert_contains "$STACKY_LAST_OUTPUT" "feature/c *"
  assert_contains "$STACKY_LAST_OUTPUT" "main"

  if [[ $STACKY_RUN_GITHUB -eq 1 ]]; then
    expect_success info --pr
    assert_contains "$STACKY_LAST_OUTPUT" "(#1)"
  else
    log "Skipping info --pr; GitHub tests disabled"
  fi

  expect_success stack info
  assert_contains "$STACKY_LAST_OUTPUT" "feature/b"

  if [[ $STACKY_RUN_GITHUB -eq 1 ]]; then
    expect_success stack info --pr
    assert_contains "$STACKY_LAST_OUTPUT" "(#2)"
  else
    log "Skipping stack info --pr; GitHub tests disabled"
  fi

  expect_success upstack info
  assert_contains "$STACKY_LAST_OUTPUT" "feature/c"
  expect_success downstack info
  assert_contains "$STACKY_LAST_OUTPUT" "main"

  expect_success s info
  expect_success us info
  expect_success ds info

  expect_success log
  assert_contains "$STACKY_LAST_OUTPUT" "Add feature C file"

  # Toggle merge config and ensure log honours flags
  write_stacky_config_file "$STACKY_HOME/.stackyconfig" false true true true
  write_stacky_config_file "$WORK_TREE/.stackyconfig" false true true true
  expect_success log
  local expected
  expected=$(git -C "$WORK_TREE" log --no-merges --first-parent)
  if [[ "$STACKY_LAST_OUTPUT" != "$expected" ]]; then
    fail "stacky log output mismatch when use_merge=true"
  fi
  write_stacky_config_file "$STACKY_HOME/.stackyconfig" false false false true
  write_stacky_config_file "$WORK_TREE/.stackyconfig" false false false true
}

test_navigation_commands() {
  log "Testing navigation commands"
  reset_repo_state
  ensure_branch feature/c

  expect_success down
  assert_contains "$STACKY_LAST_OUTPUT" "feature/b"
  local head
  head=$(run_git rev-parse --abbrev-ref HEAD)
  [[ "$head" == "feature/b" ]] || fail "Expected to be on feature/b"

  expect_success branch down
  head=$(run_git rev-parse --abbrev-ref HEAD)
  [[ "$head" == "feature/a" ]] || fail "Expected to be on feature/a"

  expect_success down
  head=$(run_git rev-parse --abbrev-ref HEAD)
  [[ "$head" == "main" ]] || fail "Expected to be on main"

  expect_failure down
  assert_contains "$STACKY_LAST_OUTPUT" "already at stack bottom"

  expect_success up
  head=$(run_git rev-parse --abbrev-ref HEAD)
  [[ "$head" == "feature/a" ]] || fail "Expected to move up to feature/a"

  expect_success branch up
  head=$(run_git rev-parse --abbrev-ref HEAD)
  [[ "$head" == "feature/b" ]] || fail "Expected to be on feature/b"

  expect_success up
  head=$(run_git rev-parse --abbrev-ref HEAD)
  [[ "$head" == "feature/c" ]] || fail "Expected to return to feature/c"
}

cleanup_branch() {
  local branch="$1"
  if run_git show-ref --verify --quiet "refs/heads/$branch"; then
    run_git checkout -q feature/c
    run_git branch -D "$branch" >/dev/null
    run_git push origin --delete "$branch" >/dev/null 2>&1 || true
  fi
}

test_branch_management() {
  log "Testing branch creation and selection"
  reset_repo_state
  ensure_branch feature/c

  cleanup_branch feature/d
  expect_success branch new feature/d
  apply_merge_config
  run_git config branch.feature/d.merge refs/heads/feature/c >/dev/null
  assert_contains "$(run_git status -sb)" "## feature/d" "Expected to be on feature/d"

  printf 'feature d change\n' >"$WORK_TREE/feature_d.txt"
  expect_success branch commit feature/e --add-all --message "Create feature e" --allow-empty --no-verify
  apply_merge_config
  run_git config branch.feature/e.merge refs/heads/feature/d >/dev/null
  assert_contains "$(run_git status -sb)" "## feature/e"

  # Test checkout selection menu using numeric input
  run_git checkout -q feature/c
  run_git branch -f feature/temp >/dev/null
  expect_success --with-input $'2\n' branch checkout
  assert_contains "$STACKY_LAST_OUTPUT" "Select branch"
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/b" ]] || fail "Expected interactive checkout to land on feature/b"

  expect_success --with-input $'feature/c\n' branch checkout
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/c" ]] || fail "Expected interactive checkout by name to return to feature/c"

  expect_failure branch checkout not-in-stack
  assert_contains "$STACKY_LAST_OUTPUT" "not found"

  expect_success sco feature/b
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/b" ]] || fail "Expected sco alias to checkout feature/b"

  expect_success s co feature/c
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/c" ]] || fail "Expected stack checkout alias to return to feature/c"

  expect_success checkout feature/b
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/b" ]] || fail "Expected root checkout command to move to feature/b"

  expect_success checkout feature/c
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/c" ]] || fail "Expected root checkout command to return to feature/c"

  expect_success b d
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/b" ]] || fail "Expected branch alias 'b d' to move down"

  expect_success b u
  [[ "$(run_git rev-parse --abbrev-ref HEAD)" == "feature/c" ]] || fail "Expected branch alias 'b u' to move up"

  cleanup_branch feature/temp
  cleanup_branch feature/e
  cleanup_branch feature/d
  run_git checkout -q feature/c
}

test_commit_and_amend() {
  log "Testing commit and amend commands"
  reset_repo_state
  ensure_branch feature/c

  printf 'new line\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  expect_success commit --message "Stacky commit test"
  local last_msg
  last_msg=$(run_git log -1 --pretty=%s)
  [[ "$last_msg" == "Stacky commit test" ]] || fail "Commit message mismatch"

  expect_failure commit
  assert_contains "$STACKY_LAST_OUTPUT" "git commit"

  local before_amend
  before_amend=$(run_git rev-parse HEAD)
  printf 'amend line\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  expect_success amend --no-verify
  local after_amend
  after_amend=$(run_git rev-parse HEAD)
  [[ "$before_amend" != "$after_amend" ]] || fail "Amend did not update commit"
  last_msg=$(run_git log -1 --pretty=%s)
  [[ "$last_msg" == "Stacky commit test" ]] || fail "Amend changed commit message unexpectedly"

  run_git reset -q --hard "$(base_commit_for feature/c)"
  run_git clean -fdx >/dev/null
}

test_push_planning_and_execution() {
  log "Testing push planning and execution"
  reset_repo_state
  ensure_branch feature/c

  printf 'push verification\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  git -C "$WORK_TREE" commit -m "local push change" >/dev/null

  expect_success stack push --no-pr --force
  assert_contains "$STACKY_LAST_OUTPUT" "Will push branch feature/c"
  if [[ -s "$GH_LOG" ]]; then
    fail "--no-pr push should not invoke gh"
  fi

  if [[ $STACKY_RUN_GITHUB -eq 1 ]]; then
    expect_success stack push --force
    assert_contains "$STACKY_LAST_OUTPUT" "already has open PR"
  else
    log "Skipping stack push with PR integration; GitHub tests disabled"
  fi

  printf 'non-tty confirmation\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  git -C "$WORK_TREE" commit -m "prepare non tty push" >/dev/null

  expect_failure --with-input $'' stack push --no-pr
  assert_contains "$STACKY_LAST_OUTPUT" "standard input is not a terminal"

  expect_success upstack push --no-pr --force
  assert_contains "$STACKY_LAST_OUTPUT" "feature/c"

  expect_success downstack push --no-pr --force
  assert_contains "$STACKY_LAST_OUTPUT" "feature/b"

  reset_repo_state
  ensure_branch feature/c
  write_stacky_config_file "$STACKY_HOME/.stackyconfig" true false false true
  write_stacky_config_file "$WORK_TREE/.stackyconfig" true false false true
  printf 'skip confirm push\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  git -C "$WORK_TREE" commit -m "enable skip confirm" >/dev/null
  expect_success stack push --no-pr
  assert_not_contains "$STACKY_LAST_OUTPUT" "Proceed?" "skip_confirm should bypass interactive prompt"
  write_stacky_config_file "$STACKY_HOME/.stackyconfig" false false false true
  write_stacky_config_file "$WORK_TREE/.stackyconfig" false false false true

  reset_repo_state
  ensure_branch feature/c
  ensure_alt_remote
  printf 'remote override change\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  git -C "$WORK_TREE" commit -m "prepare alt remote push" >/dev/null
  : >"$GH_LOG"
  expect_success stack push --remote-name alt --no-pr --force
  assert_contains "$STACKY_LAST_OUTPUT" "alt/feature/c"
  if [[ -s "$GH_LOG" ]]; then
    fail "--no-pr stack push should not invoke gh when using alternate remote"
  fi

  printf 'root alias push\n' >>"$WORK_TREE/feature_c.txt"
  run_git add feature_c.txt
  git -C "$WORK_TREE" commit -m "root alias push" >/dev/null
  : >"$GH_LOG"
  expect_success --remote-name alt push --no-pr --force
  assert_contains "$STACKY_LAST_OUTPUT" "alt/feature/c"
  if [[ -s "$GH_LOG" ]]; then
    fail "--no-pr root push alias should not invoke gh"
  fi
  cleanup_alt_remote
  reset_repo_state
}

setup_conflict_scenario() {
  run_git checkout -q feature/c
  run_git reset -q --hard "$(base_commit_for feature/c)"
  run_git clean -fdx >/dev/null
  apply_merge_config
  git -C "$PEER_TREE" fetch >/dev/null
  git -C "$PEER_TREE" checkout -q feature/a
  git -C "$PEER_TREE" checkout -q feature/a
  echo peer >"$PEER_TREE/conflict.txt"
  git -C "$PEER_TREE" add conflict.txt
  git -C "$PEER_TREE" commit -m "Peer updates conflict" >/dev/null
  git -C "$PEER_TREE" push >/dev/null
  run_git checkout -q feature/b
  run_git fetch --all >/dev/null
  run_git checkout -q feature/a
  run_git reset -q --hard origin/feature/a
  run_git checkout -q feature/b
  echo local >"$WORK_TREE/conflict.txt"
  run_git add conflict.txt
  git -C "$WORK_TREE" commit -m "Local conflict change" >/dev/null
}

test_sync_and_conflicts() {
  log "Testing sync and conflict handling"
  reset_repo_state
  setup_conflict_scenario

  ensure_branch feature/b
  expect_failure stack sync
  assert_contains "$STACKY_LAST_OUTPUT" "could not apply" "Expected sync to surface git conflict"

  echo resolved >"$WORK_TREE/conflict.txt"
  run_git add conflict.txt

  expect_failure continue
  assert_contains "$STACKY_LAST_OUTPUT" "no pending operation"

  printf '{"branch":"%s"}' "$(run_git rev-parse --abbrev-ref HEAD)" >"$STATE_FILE"
  expect_success continue
  assert_contains "$STACKY_LAST_OUTPUT" "Resumed on branch" "Expected continue to resume recorded branch state"

  printf '{"sync":["feature/a"]}' >"$STATE_FILE"
  expect_failure continue
  assert_contains "$STACKY_LAST_OUTPUT" "sync/fold operations not implemented"

  run_git reset -q --hard HEAD
  run_git clean -fdx >/dev/null

  reset_repo_state
}

setup_fold_fixture() {
  reset_repo_state
  ensure_branch feature/c
  run_git checkout -q feature/b
  printf 'fold change\n' >>"$WORK_TREE/feature_b_extra.txt"
  run_git add feature_b_extra.txt
  git -C "$WORK_TREE" commit -m "Add extra for fold" >/dev/null
  run_git checkout -q feature/c
}

test_fold_operations() {
  log "Testing fold command"
  setup_fold_fixture
  expect_success stack sync
  expect_success fold --allow-empty
  assert_not_contains "$(run_git branch)" "feature/c" "Expected feature/c to be removed after fold"
  reset_repo_state
  expect_failure fold
}

setup_update_fixture() {
  reset_repo_state
  git -C "$PEER_TREE" fetch >/dev/null
  git -C "$PEER_TREE" checkout -q main
  printf 'peer main update\n' >>"$PEER_TREE/README.md"
  git -C "$PEER_TREE" commit -am "Update main" >/dev/null
  git -C "$PEER_TREE" push >/dev/null
}

test_update_workflow() {
  log "Testing update workflow"
  setup_update_fixture
  ensure_branch feature/c
  expect_success update --force
  assert_contains "$STACKY_LAST_OUTPUT" "Updated bottom branches:" "Expected update to list refreshed branches"
  reset_repo_state
}

collect_inbox_output() {
  expect_success inbox
  assert_contains "$STACKY_LAST_OUTPUT" "Feature"
  expect_success inbox --compact
  assert_contains "$STACKY_LAST_OUTPUT" "- #" "Expected compact inbox entries to be prefixed with '-'"
}

test_github_inbox() {
  log "Testing GitHub inbox and metadata"
  reset_repo_state
  if [[ $STACKY_RUN_GITHUB -eq 1 ]]; then
    collect_inbox_output
  else
    log "Skipping inbox command; GitHub tests disabled"
  fi
  expect_failure prs
  assert_contains "$STACKY_LAST_OUTPUT" "not implemented"
}

test_unimplemented_commands() {
  log "Testing unimplemented command placeholders"
  reset_repo_state
  expect_failure import placeholder
  assert_contains "$STACKY_LAST_OUTPUT" "import: not implemented yet"

  expect_failure adopt placeholder
  assert_contains "$STACKY_LAST_OUTPUT" "adopt: not implemented yet"

  expect_failure land
  assert_contains "$STACKY_LAST_OUTPUT" "land: not implemented yet"

  expect_failure upstack onto placeholder
  assert_contains "$STACKY_LAST_OUTPUT" "upstack onto: not implemented yet"

  expect_failure upstack as placeholder
  assert_contains "$STACKY_LAST_OUTPUT" "upstack as: not implemented yet"
}

create_large_stack() {
  reset_repo_state
  ensure_branch feature/c
  local i
  for ((i=1; i<=20; i++)); do
    local name="bulk/$i"
    cleanup_branch "$name"
    expect_success branch new "$name"
    run_git config "branch.${name}.merge" refs/heads/feature/c >/dev/null
    printf 'bulk %d\n' "$i" >>"$WORK_TREE/bulk.txt"
    run_git add bulk.txt >/dev/null 2>&1 || true
    git -C "$WORK_TREE" commit -am "Add bulk $i" >/dev/null
  done
}

cleanup_large_stack() {
  local i
  for ((i=1; i<=20; i++)); do
    cleanup_branch "bulk/$i"
  done
  run_git checkout -q feature/c
  run_git reset -q --hard "$(base_commit_for feature/c)"
  run_git clean -fdx >/dev/null
}

test_large_stack_rendering() {
  log "Testing large stack rendering"
  create_large_stack
  expect_success info
  assert_contains "$STACKY_LAST_OUTPUT" "bulk/20"
  cleanup_large_stack
}

outside_repo_error() {
  local tmp
  tmp=$(mktemp -d)
  pushd "$tmp" >/dev/null
  local status=0
  STACKY_LAST_OUTPUT=$(env HOME="$STACKY_HOME" PATH="$GH_STUB_DIR:$ORIGINAL_PATH" GH_LOG="$GH_LOG" GH_REPO="$GH_REPO_SLUG" "$STACKY_BIN" info 2>&1) || status=$?
  popd >/dev/null
  STACKY_LAST_STATUS=$status
  rm -rf "$tmp"
  if [[ $status -eq 0 ]]; then
    fail "stacky info outside repo should fail"
  fi
}

test_error_handling() {
  log "Testing error handling and edge cases"
  reset_repo_state
  outside_repo_error
}

run_all_tests() {
  test_global_cli
  test_visualization_commands
  test_navigation_commands
  test_branch_management
  test_commit_and_amend
  test_push_planning_and_execution
  test_sync_and_conflicts
  test_fold_operations
  test_update_workflow
  test_github_inbox
  test_unimplemented_commands
  test_large_stack_rendering
  test_error_handling
  log "All test suites completed successfully"
}

setup_environment
run_all_tests
