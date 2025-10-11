package githubcli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/pmenglund/stacky/internal/githubcli/fakes"

	graphql "github.com/cli/shurcooL-graphql"
	"github.com/stretchr/testify/require"
)

type fakeRepository struct {
	host  string
	owner string
	name  string
}

func (f fakeRepository) Host() string  { return f.host }
func (f fakeRepository) Owner() string { return f.owner }
func (f fakeRepository) Name() string  { return f.name }

func TestListPRsParsesOutput(t *testing.T) {
	var capturedVars map[string]interface{}
	gql := &fakes.FakeGqlClient{}
	gql.QueryWithContextStub = func(_ context.Context, _ string, query interface{}, variables map[string]interface{}) error {
		capturedVars = variables
		prQuery, ok := query.(*pullRequestSearchQuery)
		require.True(t, ok)
		*prQuery = pullRequestSearchQuery{
			Search: struct {
				Nodes []struct {
					PullRequest pullRequestNode `graphql:"... on PullRequest"`
				}
			}{
				Nodes: []struct {
					PullRequest pullRequestNode `graphql:"... on PullRequest"`
				}{
					{
						PullRequest: pullRequestNode{
							ID:             graphql.ID("abc"),
							Number:         1,
							State:          graphql.String("OPEN"),
							URL:            graphql.String("https://example.com"),
							Title:          graphql.String("Title"),
							BaseRefName:    graphql.String("main"),
							HeadRefName:    graphql.String("feature"),
							Mergeable:      graphql.String("MERGEABLE"),
							UpdatedAt:      time.Date(2024, 4, 7, 0, 0, 0, 0, time.UTC),
							CreatedAt:      time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC),
							ReviewDecision: graphql.String("APPROVED"),
							IsDraft:        graphql.Boolean(false),
							Author: struct {
								Login graphql.String `graphql:"login"`
							}{Login: graphql.String("octo")},
							ReviewRequests: struct {
								Nodes []struct {
									RequestedReviewer struct {
										Typename graphql.String `graphql:"__typename"`
										User     struct {
											Login graphql.String
										} `graphql:"... on User"`
										Team struct {
											Slug graphql.String
										} `graphql:"... on Team"`
									} `graphql:"requestedReviewer"`
								}
							}{
								Nodes: []struct {
									RequestedReviewer struct {
										Typename graphql.String `graphql:"__typename"`
										User     struct {
											Login graphql.String
										} `graphql:"... on User"`
										Team struct {
											Slug graphql.String
										} `graphql:"... on Team"`
									} `graphql:"requestedReviewer"`
								}{
									{
										RequestedReviewer: struct {
											Typename graphql.String `graphql:"__typename"`
											User     struct {
												Login graphql.String
											} `graphql:"... on User"`
											Team struct {
												Slug graphql.String
											} `graphql:"... on Team"`
										}{
											Typename: graphql.String("User"),
											User: struct {
												Login graphql.String
											}{Login: graphql.String("reviewer")},
										},
									},
								},
							},
						},
					},
				},
			},
		}
		return nil
	}
	client := NewWithClients(&fakes.FakeRestClient{}, gql, fakeRepository{owner: "cli", name: "cli"})

	prs, err := client.ListPRs(context.Background(), ListParams{Author: "@me", State: "open"})
	require.NoError(t, err)
	require.Len(t, prs, 1)
	require.Equal(t, "feature", prs[0].HeadRef)
	require.Equal(t, "reviewer", prs[0].ReviewRequests[0].Login)

	require.Contains(t, string(capturedVars["query"].(graphql.String)), "author:me")
	require.Contains(t, string(capturedVars["query"].(graphql.String)), "is:open")
}

func TestListPRsPropagatesError(t *testing.T) {
	gql := &fakes.FakeGqlClient{}
	gql.QueryWithContextReturns(errors.New("boom"))
	client := NewWithClients(&fakes.FakeRestClient{}, gql, fakeRepository{owner: "cli", name: "cli"})

	_, err := client.ListPRs(context.Background(), ListParams{})
	require.Error(t, err)
}

func TestListPRsWithSearchAddsTerm(t *testing.T) {
	var capturedVars map[string]interface{}
	gql := &fakes.FakeGqlClient{}
	gql.QueryWithContextStub = func(_ context.Context, _ string, _ interface{}, variables map[string]interface{}) error {
		capturedVars = variables
		return nil
	}
	client := NewWithClients(&fakes.FakeRestClient{}, gql, fakeRepository{owner: "cli", name: "cli"})

	_, err := client.ListPRs(context.Background(), ListParams{Search: "review-requested:@me"})
	require.NoError(t, err)
	require.Contains(t, string(capturedVars["query"].(graphql.String)), "review-requested:@me")
}

func TestCreatePRValidatesParams(t *testing.T) {
	client := NewWithClients(&fakes.FakeRestClient{}, &fakes.FakeGqlClient{}, fakeRepository{owner: "cli", name: "cli"})

	err := client.CreatePR(context.Background(), CreateParams{Head: "", Base: "main"})
	require.Error(t, err)

	err = client.CreatePR(context.Background(), CreateParams{Head: "feature", Base: ""})
	require.Error(t, err)
}

func TestCreatePRUsesREST(t *testing.T) {
	var (
		capturedMethod string
		capturedPath   string
		capturedBody   []byte
	)
	rest := &fakes.FakeRestClient{}
	rest.DoWithContextStub = func(_ context.Context, method string, path string, body io.Reader, response interface{}) error {
		capturedMethod = method
		capturedPath = path
		if body != nil {
			data, err := io.ReadAll(body)
			require.NoError(t, err)
			capturedBody = append([]byte(nil), data...)
		}
		switch resp := response.(type) {
		case *map[string]interface{}:
			*resp = map[string]interface{}{}
		}
		return nil
	}
	client := NewWithClients(rest, &fakes.FakeGqlClient{}, fakeRepository{owner: "cli", name: "cli"})

	err := client.CreatePR(context.Background(), CreateParams{Head: "feature", Base: "main"})
	require.NoError(t, err)

	require.Equal(t, http.MethodPost, capturedMethod)
	require.Equal(t, "repos/cli/cli/pulls", capturedPath)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(capturedBody, &payload))
	require.Equal(t, "feature", payload["head"])
	require.Equal(t, "main", payload["base"])
	require.Equal(t, "feature", payload["title"])
}

func TestEditPRBaseValidatesParams(t *testing.T) {
	client := NewWithClients(&fakes.FakeRestClient{}, &fakes.FakeGqlClient{}, fakeRepository{owner: "cli", name: "cli"})
	require.Error(t, client.EditPRBase(context.Background(), 0, "main"))
	require.Error(t, client.EditPRBase(context.Background(), 3, ""))
}

func TestEditPRBaseUsesREST(t *testing.T) {
	var (
		capturedMethod string
		capturedPath   string
		capturedBody   []byte
	)
	rest := &fakes.FakeRestClient{}
	rest.DoWithContextStub = func(_ context.Context, method string, path string, body io.Reader, response interface{}) error {
		capturedMethod = method
		capturedPath = path
		if body != nil {
			data, err := io.ReadAll(body)
			require.NoError(t, err)
			capturedBody = append([]byte(nil), data...)
		}
		switch resp := response.(type) {
		case *map[string]interface{}:
			*resp = map[string]interface{}{}
		}
		return nil
	}
	client := NewWithClients(rest, &fakes.FakeGqlClient{}, fakeRepository{owner: "cli", name: "cli"})

	err := client.EditPRBase(context.Background(), 42, "develop")
	require.NoError(t, err)

	require.Equal(t, http.MethodPatch, capturedMethod)
	require.Equal(t, "repos/cli/cli/pulls/42", capturedPath)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(capturedBody, &payload))
	require.Equal(t, "develop", payload["base"])
}
