package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/pmenglund/stacky/internal/engine"
)

func TestPlanRequiresWork(t *testing.T) {
	t.Parallel()

	require.False(t, planRequiresWork(engine.PushPlan{}))

	plan := engine.PushPlan{
		Actions: []engine.PushAction{
			{Branch: "base", IsBase: true},
			{Branch: "feature", Push: true},
		},
	}
	require.True(t, planRequiresWork(plan))

	plan.Actions[1] = engine.PushAction{Branch: "feature", RemoteExists: true}
	require.False(t, planRequiresWork(plan))

	plan.Actions[1] = engine.PushAction{Branch: "feature", PRAction: engine.PRActionCreate}
	require.True(t, planRequiresWork(plan))
}

func TestRenderPushPlan(t *testing.T) {
	t.Parallel()

	out := renderPushPlan(engine.PushPlan{
		Remote: "origin",
		Actions: []engine.PushAction{
			{Branch: "main", IsBase: true},
			{Branch: "feature", Push: true},
			{Branch: "cleanup", RemoteExists: true, HasPR: true, PRNumber: 42},
			{Branch: "retarget", RemoteExists: true, PRAction: engine.PRActionUpdateBase, PRNumber: 7, Parent: "main"},
		},
	})

	require.Contains(t, out, "✓ Not pushing base branch main")
	require.Contains(t, out, "- Will push branch feature to origin/feature")
	require.Contains(t, out, "✓ Branch cleanup already has open PR #42")
	require.Contains(t, out, "will change PR base")
}

func TestConfirmPushAcceptsYes(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader("yes\n"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})

	require.NoError(t, confirmPush(cmd))
	require.Contains(t, out.String(), "Proceed?")
}

func TestConfirmPushRejectsNo(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader("no\n"))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	err := confirmPush(cmd)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not confirmed")
}

func TestConfirmPushRejectsNonTerminal(t *testing.T) {
	t.Parallel()

	f, err := os.CreateTemp(t.TempDir(), "stdin")
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })

	cmd := &cobra.Command{}
	cmd.SetIn(f)

	err = confirmPush(cmd)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not a terminal")
}

func TestIsTerminalDetectsReaderType(t *testing.T) {
	t.Parallel()

	require.True(t, isTerminal(strings.NewReader("input")))

	f, err := os.CreateTemp(t.TempDir(), "stdin")
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })

	require.False(t, isTerminal(f))
}
