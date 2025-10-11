package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pmenglund/stacky/internal/githubcli"
)

type fakeInboxEngine struct {
	authored []githubcli.PullRequest
	review   []githubcli.PullRequest
	err      error
}

func (f *fakeInboxEngine) AuthoredPullRequests(context.Context) ([]githubcli.PullRequest, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.authored, nil
}

func (f *fakeInboxEngine) ReviewRequestedPullRequests(context.Context) ([]githubcli.PullRequest, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.review, nil
}

func TestRenderInboxCategorizesPRs(t *testing.T) {
	eng := &fakeInboxEngine{
		authored: []githubcli.PullRequest{
			{Number: 1, Title: "Draft", HeadRef: "feature", BaseRef: "main", UpdatedAt: "2024-04-07T00:00:00Z", IsDraft: true},
			{Number: 2, Title: "Needs Review", HeadRef: "feature2", BaseRef: "main", UpdatedAt: "2024-04-06T00:00:00Z", ReviewRequests: []struct {
				Login string `json:"login"`
			}{{Login: "reviewer"}}},
			{Number: 3, Title: "Approved", HeadRef: "feature3", BaseRef: "main", UpdatedAt: "2024-04-05T00:00:00Z", ReviewDecision: "APPROVED"},
		},
		review: []githubcli.PullRequest{
			{Number: 4, Title: "Needs Your Review", HeadRef: "other", BaseRef: "main", UpdatedAt: "2024-04-04T00:00:00Z", Author: struct {
				Login string `json:"login"`
			}{Login: "octocat"}},
		},
	}

	out, err := renderInbox(context.Background(), eng, true)
	require.NoError(t, err)
	require.Contains(t, out, "Your PRs - Waiting on You:")
	require.Contains(t, out, "Your PRs - Waiting on Review:")
	require.Contains(t, out, "Your PRs - Approved:")
	require.Contains(t, out, "Pull Requests Awaiting Your Review:")
	require.Contains(t, out, "#1")
	require.Contains(t, out, "#4")
}

func TestRenderInboxNoPRs(t *testing.T) {
	eng := &fakeInboxEngine{}
	out, err := renderInbox(context.Background(), eng, true)
	require.NoError(t, err)
	require.Contains(t, out, "No active pull requests authored by you")
	require.Contains(t, out, "No pull requests awaiting your review")
}

func TestRenderInboxPropagatesError(t *testing.T) {
	eng := &fakeInboxEngine{err: errors.New("boom")}
	_, err := renderInbox(context.Background(), eng, false)
	require.Error(t, err)
	require.Contains(t, err.Error(), "boom")
}

func TestParseTimeHandlesFormats(t *testing.T) {
	t.Parallel()

	valid := "2024-04-07T12:34:56Z"
	parsed := parseTime(valid)
	require.False(t, parsed.IsZero())
	require.Equal(t, 2024, parsed.Year())
	require.Equal(t, time.April, parsed.Month())
	require.Equal(t, 7, parsed.Day())

	require.True(t, parseTime("").IsZero())
	require.True(t, parseTime("not-a-time").IsZero())
}

func TestSortPRsOrdersDescendingByUpdate(t *testing.T) {
	t.Parallel()

	prs := []githubcli.PullRequest{
		{Number: 1, UpdatedAt: "2024-04-05T00:00:00Z"},
		{Number: 2, UpdatedAt: "2024-04-07T00:00:00Z"},
		{Number: 3, UpdatedAt: "2024-04-06T00:00:00Z"},
	}

	sortPRs(prs)

	require.Equal(t, []int{2, 3, 1}, []int{prs[0].Number, prs[1].Number, prs[2].Number})
}

func TestFormatPRListCompact(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	prs := []githubcli.PullRequest{
		{
			Number:    42,
			Title:     "Update feature",
			HeadRef:   "feature",
			BaseRef:   "main",
			UpdatedAt: "2024-04-07T11:00:00Z",
			Author: struct {
				Login string `json:"login"`
			}{Login: "octocat"},
		},
	}

	formatPRList(&b, prs, true, true)

	out := b.String()
	require.Contains(t, out, "#42 Update feature (feature -> main)")
	require.Contains(t, out, "by octocat")
	require.Contains(t, out, "[updated 2024-04-07]")
}

func TestFormatPRListDetailed(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	prs := []githubcli.PullRequest{
		{
			Number:    99,
			Title:     "Implement thing",
			HeadRef:   "topic",
			BaseRef:   "develop",
			URL:       "https://example.com/pr/99",
			UpdatedAt: "2024-04-08T09:00:00Z",
			CreatedAt: "2024-04-01T09:00:00Z",
		},
	}

	formatPRList(&b, prs, false, false)

	out := b.String()
	require.Contains(t, out, "#99 Implement thing")
	require.Contains(t, out, "topic -> develop")
	require.Contains(t, out, "https://example.com/pr/99")
	require.Contains(t, out, "Updated: 2024-04-08")
	require.Contains(t, out, "Created: 2024-04-01")
}

func TestShortDateTruncates(t *testing.T) {
	t.Parallel()
	require.Equal(t, "2024-04-07", shortDate("2024-04-07T15:04:05Z"))
	require.Equal(t, "", shortDate(""))
	require.Equal(t, "2024", shortDate("2024"))
}
