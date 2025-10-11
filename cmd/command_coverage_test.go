package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/pmenglund/stacky/internal/engine"
	"github.com/pmenglund/stacky/internal/githubcli"
)

func TestPushCommandsAttemptPush(t *testing.T) {
	cases := []struct {
		name     string
		factory  func() *cobra.Command
		checkout string
	}{
		{"alias", newPushAliasCmd, "feature"},
		{"stack", newStackPushCmd, "main"},
		{"downstack", newDownstackPushCmd, "feature"},
		{"upstack", newUpstackPushCmd, "feature"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repoDir := initGitRepo(t)
			t.Setenv("HOME", t.TempDir())
			ensureStackBranches(t, repoDir)

			withWorkingDir(t, repoDir, func() {
				runGit(t, repoDir, "checkout", tc.checkout)
				cmd := tc.factory()
				cmd.SetContext(context.Background())
				_ = cmd.Flags().Set("force", "true")
				err := cmd.RunE(cmd, nil)
				require.Error(t, err)
			})
		})
	}
}

func TestSyncCommands(t *testing.T) {
	cases := []struct {
		name     string
		factory  func() *cobra.Command
		checkout string
	}{
		{"alias", newSyncAliasCmd, "feature"},
		{"stack", newStackSyncCmd, "main"},
		{"downstack", newDownstackSyncCmd, "sub"},
		{"upstack", newUpstackSyncCmd, "feature"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repoDir := initGitRepo(t)
			t.Setenv("HOME", t.TempDir())
			ensureStackBranches(t, repoDir)

			withWorkingDir(t, repoDir, func() {
				runGit(t, repoDir, "checkout", tc.checkout)
				cmd := tc.factory()
				cmd.SetContext(context.Background())
				err := cmd.RunE(cmd, nil)
				require.NoError(t, err)
			})
		})
	}
}

func TestStackOnlyCheckoutCommand(t *testing.T) {
	repoDir := initGitRepo(t)
	t.Setenv("HOME", t.TempDir())
	ensureStackBranches(t, repoDir)

	withWorkingDir(t, repoDir, func() {
		runGit(t, repoDir, "checkout", "feature")
		cmd := newStackOnlyCheckoutCmd()
		cmd.SetContext(context.Background())
		cmd.SetIn(strings.NewReader("sub\n"))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := cmd.RunE(cmd, []string{"sub"})
		require.NoError(t, err)
	})

	head := runGit(t, repoDir, "symbolic-ref", "--short", "HEAD")
	require.Equal(t, "sub\n", head)
}

func TestUpdateCommandHandlesMissingRemote(t *testing.T) {
	repoDir := initGitRepo(t)
	t.Setenv("HOME", t.TempDir())
	ensureStackBranches(t, repoDir)

	withWorkingDir(t, repoDir, func() {
		cmd := newUpdateCmd()
		cmd.SetContext(context.Background())
		_ = cmd.Flags().Set("force", "true")
		err := cmd.RunE(cmd, nil)
		require.Error(t, err)
	})
}

type inboxStub struct{}

func (i inboxStub) ListPRs(context.Context, githubcli.ListParams) ([]githubcli.PullRequest, error) {
	return []githubcli.PullRequest{}, nil
}

func (i inboxStub) CreatePR(context.Context, githubcli.CreateParams) error { return nil }

func (i inboxStub) EditPRBase(context.Context, int, string) error { return nil }

func TestInboxAndInfoCommandsRender(t *testing.T) {
	repoDir := initGitRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	ensureStackBranches(t, repoDir)

	ctx := withEngineOptions(context.Background(), engine.Options{RepoPath: repoDir, HomeDir: home, GitHub: inboxStub{}})

	withWorkingDir(t, repoDir, func() {
		inbox := newInboxCmd()
		inbox.SetContext(ctx)
		inbox.SetOut(&bytes.Buffer{})
		inbox.SetErr(&bytes.Buffer{})
		require.NoError(t, inbox.RunE(inbox, nil))

		info := newInfoCmd()
		info.SetContext(ctx)
		info.SetOut(&bytes.Buffer{})
		info.SetErr(&bytes.Buffer{})
		require.NoError(t, info.RunE(info, nil))
	})
}
