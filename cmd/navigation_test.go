package cmd

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunDownChecksOutParentBranch(t *testing.T) {
	repoDir := initGitRepo(t)
	t.Setenv("HOME", t.TempDir())

	withWorkingDir(t, repoDir, func() {
		create := newBranchNewCmd()
		create.SetContext(context.Background())
		require.NoError(t, create.RunE(create, []string{"feature"}))
	})

	cmd := newDownCmd()
	cmd.SetContext(context.Background())
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})

	withWorkingDir(t, repoDir, func() {
		require.NoError(t, cmd.RunE(cmd, nil))
	})

	head := runGit(t, repoDir, "symbolic-ref", "--short", "HEAD")
	require.Equal(t, "main\n", head)
	require.Contains(t, out.String(), "Checked out main")
}

func TestRunUpChecksOutChildBranch(t *testing.T) {
	repoDir := initGitRepo(t)
	t.Setenv("HOME", t.TempDir())

	withWorkingDir(t, repoDir, func() {
		create := newBranchNewCmd()
		create.SetContext(context.Background())
		require.NoError(t, create.RunE(create, []string{"feature"}))
		runGit(t, repoDir, "checkout", "main")
	})

	cmd := newUpCmd()
	cmd.SetContext(context.Background())
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})

	withWorkingDir(t, repoDir, func() {
		require.NoError(t, cmd.RunE(cmd, nil))
	})

	head := runGit(t, repoDir, "symbolic-ref", "--short", "HEAD")
	require.Equal(t, "feature\n", head)
	require.Contains(t, out.String(), "Checked out feature")
}
