package fakes_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/pmenglund/stacky/internal/githubcli/fakes"
	"github.com/stretchr/testify/require"
)

func TestFakeRestClientRecordsCallsAndReturnsConfiguredError(t *testing.T) {
	t.Parallel()

	fake := &fakes.FakeRestClient{}
	expected := errors.New("fail")
	fake.DoWithContextReturns(expected)

	ctx := context.Background()
	err := fake.DoWithContext(ctx, "GET", "/path", nil, nil)

	require.Equal(t, expected, err)
	require.Equal(t, 1, fake.DoWithContextCallCount())

	gotCtx, method, path, body, payload := fake.DoWithContextArgsForCall(0)
	require.Equal(t, ctx, gotCtx)
	require.Equal(t, "GET", method)
	require.Equal(t, "/path", path)
	require.Nil(t, body)
	require.Nil(t, payload)
	require.Len(t, fake.Invocations()["DoWithContext"], 1)
}

func TestFakeGqlClientSupportsStub(t *testing.T) {
	t.Parallel()

	fake := &fakes.FakeGqlClient{}
	ctx := context.Background()

	fake.QueryWithContextCalls(func(callCtx context.Context, query string, target interface{}, vars map[string]interface{}) error {
		require.Equal(t, ctx, callCtx)
		require.Equal(t, "query { viewer { login } }", query)
		require.Empty(t, vars)
		require.IsType(t, &struct{}{}, target)
		return nil
	})

	err := fake.QueryWithContext(ctx, "query { viewer { login } }", &struct{}{}, nil)

	require.NoError(t, err)
	require.Equal(t, 1, fake.QueryWithContextCallCount())
	require.Len(t, fake.Invocations()["QueryWithContext"], 1)
}

func TestFakeRestClientReturnsOnCallOverrides(t *testing.T) {
	t.Parallel()

	fake := &fakes.FakeRestClient{}
	firstErr := errors.New("first")
	secondErr := errors.New("second")
	fake.DoWithContextReturns(firstErr)
	fake.DoWithContextReturnsOnCall(1, secondErr)

	ctx := context.Background()
	err := fake.DoWithContext(ctx, "GET", "/", nil, nil)
	require.Equal(t, firstErr, err)

	err = fake.DoWithContext(ctx, "GET", "/", nil, nil)
	require.Equal(t, secondErr, err)

	fake.DoWithContextCalls(func(context.Context, string, string, io.Reader, interface{}) error { return nil })
	require.NoError(t, fake.DoWithContext(ctx, "POST", "/", nil, nil))
}

func TestFakeGqlClientReturnsControlsOutput(t *testing.T) {
	t.Parallel()

	fake := &fakes.FakeGqlClient{}
	expected := errors.New("boom")
	fake.QueryWithContextReturns(expected)

	ctx := context.Background()
	err := fake.QueryWithContext(ctx, "Query", &struct{}{}, nil)
	require.Equal(t, expected, err)

	fake.QueryWithContextReturnsOnCall(1, nil)
	_, query, target, _ := fake.QueryWithContextArgsForCall(0)
	require.Equal(t, "Query", query)
	require.IsType(t, &struct{}{}, target)

	require.NoError(t, fake.QueryWithContext(ctx, "Query", &struct{}{}, nil))
}
