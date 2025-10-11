package githubcli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	gh "github.com/cli/go-gh"
	"github.com/cli/go-gh/pkg/api"
	ghrepo "github.com/cli/go-gh/pkg/repository"
	graphql "github.com/cli/shurcooL-graphql"
)

// Client describes the interactions stacky performs with the GitHub CLI.
type Client interface {
	ListPRs(ctx context.Context, params ListParams) ([]PullRequest, error)
	CreatePR(ctx context.Context, params CreateParams) error
	EditPRBase(ctx context.Context, number int, base string) error
}

//counterfeiter:generate -o fakes/fake_rest_client.go . restClient
type restClient interface {
	DoWithContext(ctx context.Context, method string, path string, body io.Reader, response interface{}) error
}

//counterfeiter:generate -o fakes/fake_gql_client.go . gqlClient
type gqlClient interface {
	QueryWithContext(ctx context.Context, name string, query interface{}, variables map[string]interface{}) error
}

type restClientAdapter struct {
	client api.RESTClient
}

func (a restClientAdapter) DoWithContext(ctx context.Context, method string, path string, body io.Reader, response interface{}) error {
	return a.client.DoWithContext(ctx, method, path, body, response)
}

type gqlClientAdapter struct {
	client api.GQLClient
}

func (a gqlClientAdapter) QueryWithContext(ctx context.Context, name string, query interface{}, variables map[string]interface{}) error {
	return a.client.QueryWithContext(ctx, name, query, variables)
}

type client struct {
	restFactory func() (restClient, error)
	gqlFactory  func() (gqlClient, error)
	repoFactory func() (ghrepo.Repository, error)

	restOnce sync.Once
	rest     restClient
	restErr  error

	gqlOnce sync.Once
	gql     gqlClient
	gqlErr  error

	repoOnce sync.Once
	repo     ghrepo.Repository
	repoErr  error
}

// New constructs a client backed by go-gh API helpers.
func New() Client {
	return &client{
		restFactory: func() (restClient, error) {
			rc, err := gh.RESTClient(nil)
			if err != nil {
				return nil, err
			}
			return restClientAdapter{client: rc}, nil
		},
		gqlFactory: func() (gqlClient, error) {
			gc, err := gh.GQLClient(nil)
			if err != nil {
				return nil, err
			}
			return gqlClientAdapter{client: gc}, nil
		},
		repoFactory: func() (ghrepo.Repository, error) {
			return gh.CurrentRepository()
		},
	}
}

// NewWithClients allows tests to supply fake GitHub clients.
func NewWithClients(rest restClient, gql gqlClient, repo ghrepo.Repository) Client {
	return &client{
		restFactory: func() (restClient, error) {
			if rest == nil {
				return nil, fmt.Errorf("githubcli: rest client not provided")
			}
			return rest, nil
		},
		gqlFactory: func() (gqlClient, error) {
			if gql == nil {
				return nil, fmt.Errorf("githubcli: gql client not provided")
			}
			return gql, nil
		},
		repoFactory: func() (ghrepo.Repository, error) {
			if repo == nil {
				return nil, fmt.Errorf("githubcli: repository not provided")
			}
			return repo, nil
		},
	}
}

func (c *client) restClient() (restClient, error) {
	c.restOnce.Do(func() {
		c.rest, c.restErr = c.restFactory()
	})
	return c.rest, c.restErr
}

func (c *client) gqlClient() (gqlClient, error) {
	c.gqlOnce.Do(func() {
		c.gql, c.gqlErr = c.gqlFactory()
	})
	return c.gql, c.gqlErr
}

func (c *client) currentRepo() (ghrepo.Repository, error) {
	c.repoOnce.Do(func() {
		c.repo, c.repoErr = c.repoFactory()
	})
	return c.repo, c.repoErr
}

// ListParams captures high-level filters used when listing PRs.
type ListParams struct {
	Author string
	Head   string
	State  string
	Search string
}

// CreateParams describes the arguments used when opening a new pull request.
type CreateParams struct {
	Head  string
	Base  string
	Title string
	Body  string
}

// PullRequest mirrors the fields consumed by the CLI presentation.
type PullRequest struct {
	ID             string `json:"id"`
	Number         int    `json:"number"`
	State          string `json:"state"`
	URL            string `json:"url"`
	Title          string `json:"title"`
	BaseRef        string `json:"baseRefName"`
	HeadRef        string `json:"headRefName"`
	Mergeable      string `json:"mergeable"`
	UpdatedAt      string `json:"updatedAt"`
	CreatedAt      string `json:"createdAt"`
	ReviewDecision string `json:"reviewDecision"`
	IsDraft        bool   `json:"isDraft"`
	Author         struct {
		Login string `json:"login"`
	} `json:"author"`
	ReviewRequests []struct {
		Login string `json:"login"`
	} `json:"reviewRequests"`
}

func (c *client) ListPRs(ctx context.Context, params ListParams) ([]PullRequest, error) {
	repo, err := c.currentRepo()
	if err != nil {
		return nil, fmt.Errorf("githubcli: resolve repository: %w", err)
	}

	gql, err := c.gqlClient()
	if err != nil {
		return nil, fmt.Errorf("githubcli: construct GraphQL client: %w", err)
	}

	query := pullRequestSearchQuery{}
	vars := map[string]interface{}{
		"query":   graphql.String(buildSearchQuery(repo, params)),
		"perPage": graphql.Int(100),
	}

	if err := gql.QueryWithContext(ctx, "StackyPullRequestSearch", &query, vars); err != nil {
		return nil, fmt.Errorf("githubcli: fetch pull requests: %w", err)
	}

	return convertPullRequests(query), nil
}

func (c *client) CreatePR(ctx context.Context, params CreateParams) error {
	if params.Head == "" {
		return fmt.Errorf("githubcli: head branch required")
	}
	if params.Base == "" {
		return fmt.Errorf("githubcli: base branch required")
	}

	repo, err := c.currentRepo()
	if err != nil {
		return fmt.Errorf("githubcli: resolve repository: %w", err)
	}
	rest, err := c.restClient()
	if err != nil {
		return fmt.Errorf("githubcli: construct REST client: %w", err)
	}

	payload := map[string]interface{}{
		"head": params.Head,
		"base": params.Base,
	}

	title := strings.TrimSpace(params.Title)
	if title == "" {
		title = params.Head
	}
	payload["title"] = title

	if body := strings.TrimSpace(params.Body); body != "" {
		payload["body"] = body
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("githubcli: encode create PR payload: %w", err)
	}

	var resp map[string]interface{}
	path := fmt.Sprintf("repos/%s/%s/pulls", repo.Owner(), repo.Name())
	if err := rest.DoWithContext(ctx, http.MethodPost, path, bytes.NewReader(data), &resp); err != nil {
		return fmt.Errorf("githubcli: create pull request: %w", err)
	}

	return nil
}

func (c *client) EditPRBase(ctx context.Context, number int, base string) error {
	if number <= 0 {
		return fmt.Errorf("githubcli: invalid pull request number %d", number)
	}
	if base == "" {
		return fmt.Errorf("githubcli: base branch required")
	}

	repo, err := c.currentRepo()
	if err != nil {
		return fmt.Errorf("githubcli: resolve repository: %w", err)
	}
	rest, err := c.restClient()
	if err != nil {
		return fmt.Errorf("githubcli: construct REST client: %w", err)
	}

	payload := map[string]interface{}{"base": base}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("githubcli: encode edit PR payload: %w", err)
	}

	var resp map[string]interface{}
	path := fmt.Sprintf("repos/%s/%s/pulls/%d", repo.Owner(), repo.Name(), number)
	if err := rest.DoWithContext(ctx, http.MethodPatch, path, bytes.NewReader(data), &resp); err != nil {
		return fmt.Errorf("githubcli: update pull request base: %w", err)
	}

	return nil
}

type pullRequestSearchQuery struct {
	Search struct {
		Nodes []struct {
			PullRequest pullRequestNode `graphql:"... on PullRequest"`
		}
	} `graphql:"search(type: ISSUE, query: $query, first: $perPage)"`
}

type pullRequestNode struct {
	ID             graphql.ID     `graphql:"id"`
	Number         int            `graphql:"number"`
	State          graphql.String `graphql:"state"`
	URL            graphql.String `graphql:"url"`
	Title          graphql.String `graphql:"title"`
	BaseRefName    graphql.String `graphql:"baseRefName"`
	HeadRefName    graphql.String `graphql:"headRefName"`
	Mergeable      graphql.String `graphql:"mergeable"`
	UpdatedAt      time.Time      `graphql:"updatedAt"`
	CreatedAt      time.Time      `graphql:"createdAt"`
	ReviewDecision graphql.String `graphql:"reviewDecision"`
	IsDraft        graphql.Boolean
	Author         struct {
		Login graphql.String `graphql:"login"`
	} `graphql:"author"`
	ReviewRequests struct {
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
	} `graphql:"reviewRequests(first: 10)"`
}

func buildSearchQuery(repo ghrepo.Repository, params ListParams) string {
	terms := []string{
		fmt.Sprintf("repo:%s/%s", repo.Owner(), repo.Name()),
		"is:pr",
	}

	switch strings.ToLower(strings.TrimSpace(params.State)) {
	case "", "open":
		terms = append(terms, "is:open")
	case "closed":
		terms = append(terms, "is:closed")
	case "merged":
		terms = append(terms, "is:merged")
	case "all":
		// intentionally no state qualifier
	default:
		terms = append(terms, fmt.Sprintf("state:%s", params.State))
	}

	if params.Author != "" {
		author := strings.TrimPrefix(params.Author, "@")
		if author != "" {
			terms = append(terms, "author:"+author)
		}
	}

	if params.Head != "" {
		terms = append(terms, "head:"+params.Head)
	}

	if params.Search != "" {
		terms = append(terms, params.Search)
	}

	return strings.Join(terms, " ")
}

func convertPullRequests(query pullRequestSearchQuery) []PullRequest {
	results := make([]PullRequest, 0, len(query.Search.Nodes))

	for _, node := range query.Search.Nodes {
		pr := node.PullRequest
		if pr.Number == 0 {
			continue
		}

		result := PullRequest{
			ID:             stringifyID(pr.ID),
			Number:         pr.Number,
			State:          string(pr.State),
			URL:            string(pr.URL),
			Title:          string(pr.Title),
			BaseRef:        string(pr.BaseRefName),
			HeadRef:        string(pr.HeadRefName),
			Mergeable:      string(pr.Mergeable),
			UpdatedAt:      formatTime(pr.UpdatedAt),
			CreatedAt:      formatTime(pr.CreatedAt),
			ReviewDecision: string(pr.ReviewDecision),
			IsDraft:        bool(pr.IsDraft),
			ReviewRequests: nil,
		}
		result.Author.Login = string(pr.Author.Login)
		for _, request := range pr.ReviewRequests.Nodes {
			login := ""
			switch string(request.RequestedReviewer.Typename) {
			case "User":
				login = string(request.RequestedReviewer.User.Login)
			case "Team":
				login = string(request.RequestedReviewer.Team.Slug)
			}
			if login != "" {
				result.ReviewRequests = append(result.ReviewRequests, struct {
					Login string `json:"login"`
				}{Login: login})
			}
		}

		results = append(results, result)
	}

	return results
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func stringifyID(id graphql.ID) string {
	switch v := id.(type) {
	case nil:
		return ""
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}
