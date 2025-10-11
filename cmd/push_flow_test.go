package cmd

import (
	"bytes"
	"context"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/pmenglund/stacky/internal/engine"
	"github.com/pmenglund/stacky/internal/githubcli"
)

type stubGitHubClient struct {
	edited []struct {
		number int
		base   string
	}
}

func (s *stubGitHubClient) ListPRs(context.Context, githubcli.ListParams) ([]githubcli.PullRequest, error) {
	return nil, nil
}

func (s *stubGitHubClient) CreatePR(context.Context, githubcli.CreateParams) error {
	return nil
}

func (s *stubGitHubClient) EditPRBase(_ context.Context, number int, base string) error {
	s.edited = append(s.edited, struct {
		number int
		base   string
	}{number: number, base: base})
	return nil
}

func TestRunPushFlowExecutesPlan(t *testing.T) {
	repoDir := initGitRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	ctx := context.Background()
	gh := &stubGitHubClient{}
	eng, err := engine.New(ctx, engine.Options{RepoPath: repoDir, HomeDir: home, GitHub: gh})
	require.NoError(t, err)

	cmd := &cobra.Command{}
	cmd.SetContext(ctx)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	plan := engine.PushPlan{
		Remote: "origin",
		Actions: []engine.PushAction{
			{Branch: "feature", Parent: "main", PRNumber: 7, PRAction: engine.PRActionUpdateBase},
		},
	}
	builder := func(context.Context, string, bool) (engine.PushPlan, error) {
		return plan, nil
	}

	require.NoError(t, runPushFlow(cmd, eng, "origin", true, true, builder))
	require.Len(t, gh.edited, 1)
	require.Equal(t, 7, gh.edited[0].number)
	require.Equal(t, "main", gh.edited[0].base)
}
