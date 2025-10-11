package main

import (
	"testing"

	"github.com/pmenglund/stacky/cmd"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestExecuteRunsRootCommand(t *testing.T) {
	original := cmd.RootCmd
	t.Cleanup(func() {
		cmd.RootCmd = original
	})

	var executed bool
	root := &cobra.Command{
		RunE: func(cmd *cobra.Command, args []string) error {
			executed = true
			return nil
		},
	}
	root.SilenceErrors = true
	root.SilenceUsage = true

	cmd.RootCmd = root
	cmd.RootCmd.SetArgs([]string{})

	Execute()

	require.True(t, executed, "expected Execute to run the root command")
}
