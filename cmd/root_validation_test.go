package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateLogLevelAcceptsKnownValues(t *testing.T) {
	valid := []string{"critical", "error", "warn", "warning", "info", "debug"}
	for _, level := range valid {
		level := level
		t.Run(level, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, validateLogLevel(level))
		})
	}
}

func TestValidateLogLevelRejectsUnknownValues(t *testing.T) {
	t.Parallel()
	err := validateLogLevel("verbose")
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported")
}

func TestValidateColorModeAcceptsKnownValues(t *testing.T) {
	valid := []string{"always", "auto", "never"}
	for _, mode := range valid {
		mode := mode
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, validateColorMode(mode))
		})
	}
}

func TestValidateColorModeRejectsUnknownValues(t *testing.T) {
	t.Parallel()
	err := validateColorMode("rainbow")
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported")
}
