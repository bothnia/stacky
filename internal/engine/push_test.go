package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractRepoOwnerParsesCommonFormats(t *testing.T) {
	t.Parallel()

	require.Equal(t, "cli", extractRepoOwner("git@github.com:cli/cli.git"))
	require.Equal(t, "cli", extractRepoOwner("https://github.com/cli/cli"))
	require.Equal(t, "cli", extractRepoOwner("cli/cli"))
	require.Equal(t, "cli", extractRepoOwner("ssh://github.com/cli/cli.git"))
	require.Equal(t, "", extractRepoOwner(""))
	require.Equal(t, ".", extractRepoOwner("reponame"))
}

func TestComputePRPrefixFromConfig(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repoDir := initPushTestRepo(t)
	home := t.TempDir()

	eng, err := New(ctx, Options{RepoPath: repoDir, HomeDir: home})
	require.NoError(t, err)

	runGitCmd(t, repoDir, "config", "remote.origin.gh-resolved", "github.com/cli/cli")
	runGitCmd(t, repoDir, "config", "remote.origin.url", "https://github.com/cli/cli.git")

	prefix, err := eng.computePRPrefix(ctx, "origin")
	require.NoError(t, err)
	require.Equal(t, "cli:", prefix)

	runGitCmd(t, repoDir, "config", "remote.origin.gh-resolved", "")
	prefix, err = eng.computePRPrefix(ctx, "origin")
	require.NoError(t, err)
	require.Equal(t, "", prefix)
}

func TestApplyCherryPickAllowEmpty(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repoDir := initPushTestRepo(t)
	home := t.TempDir()

	eng, err := New(ctx, Options{RepoPath: repoDir, HomeDir: home})
	require.NoError(t, err)

	runGitCmd(t, repoDir, "checkout", "-b", "feature")
	require.NoError(t, os.WriteFile(filepath.Join(repoDir, "feature.txt"), []byte("feature"), 0o644))
	runGitCmd(t, repoDir, "add", "feature.txt")
	runGitCmd(t, repoDir, "commit", "-m", "feature change")
	commit := strings.TrimSpace(runGitCmd(t, repoDir, "rev-parse", "HEAD"))

	runGitCmd(t, repoDir, "checkout", "main")
	require.NoError(t, eng.applyCherryPick(ctx, commit, true))

	log := strings.TrimSpace(runGitCmd(t, repoDir, "log", "-1", "--pretty=%s"))
	require.Equal(t, "feature change", log)
}

func initPushTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	runGitCmd(t, dir, "init", "-b", "main")
	runGitCmd(t, dir, "config", "user.email", "engine@example.com")
	runGitCmd(t, dir, "config", "user.name", "Engine Tester")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644))
	runGitCmd(t, dir, "add", "README.md")
	runGitCmd(t, dir, "commit", "-m", "init")

	return dir
}

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "git %s failed: %s", strings.Join(args, " "), string(out))
	return string(out)
}
