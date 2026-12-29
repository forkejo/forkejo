// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package migrations

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	issues_model "forgejo.org/models/issues"
	base "forgejo.org/modules/migration"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/services/migrations/allowlist"

	gitea_sdk "code.gitea.io/sdk/gitea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func serveMigrationSource(t *testing.T, responses map[string]string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, strings.ReplaceAll(response, "{{server}}", "http://"+r.Host))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestPullRequestFlowOfUntrustedHeads(t *testing.T) {
	defer test.MockVariableValueWithReset(&setting.Migrations.AllowLocalNetworks, true, func() { require.NoError(t, allowlist.Init()) })()

	for name, getPullRequests := range map[string]func(t *testing.T) ([]*base.PullRequest, bool, error){
		"Gitea": func(t *testing.T) ([]*base.PullRequest, bool, error) {
			serverURL := serveMigrationSource(t, map[string]string{
				"/api/v1/version":      `{"version":"1.27.0"}`,
				"/api/v1/settings/api": `{"max_response_items":50}`,
				"/api/v1/repos/owner/repo/pulls": `[
					{"number":1,"user":{"id":1,"login":"author"},"head":{"label":"feature","ref":"feature","repo":{"name":"repo","owner":{"login":"owner"}}},"base":{"ref":"main"}},
					{"number":2,"user":{"id":1,"login":"author"},"head":{"label":"","ref":"feature","repo":{"name":"repo","owner":{"login":"owner"}}},"base":{"ref":"main"}}
				]`,
				"/api/v1/repos/owner/repo/issues/1/reactions": `[]`,
				"/api/v1/repos/owner/repo/issues/2/reactions": `[]`,
			})
			client, err := gitea_sdk.NewClient(serverURL, gitea_sdk.SetHTTPClient(allowlist.NewMigrationHTTPClient()))
			require.NoError(t, err)
			downloader, err := NewGiteaDownloader(t.Context(), client, serverURL, "owner/repo")
			require.NoError(t, err)
			return downloader.GetPullRequests(1, 10)
		},
		"GitLab": func(t *testing.T) ([]*base.PullRequest, bool, error) {
			serverURL := serveMigrationSource(t, map[string]string{
				"/api/v4/projects/5/merge_requests":               `[{"iid":1},{"iid":2}]`,
				"/api/v4/projects/5/merge_requests/1":             `{"iid":1,"author":{"id":1,"username":"author"},"created_at":"2026-01-01T00:00:00Z","source_branch":"feature","target_branch":"main","source_project_id":5,"target_project_id":5}`,
				"/api/v4/projects/5/merge_requests/2":             `{"iid":2,"author":{"id":1,"username":"author"},"created_at":"2026-01-01T00:00:00Z","source_branch":"feature","target_branch":"main","source_project_id":6,"target_project_id":5}`,
				"/api/v4/projects/5/merge_requests/1/award_emoji": `[]`,
				"/api/v4/projects/5/merge_requests/2/award_emoji": `[]`,
			})
			client, err := gitlab.NewClient("", gitlab.WithBaseURL(serverURL))
			require.NoError(t, err)
			downloader := &GitlabDownloader{ctx: t.Context(), client: client, baseURL: serverURL, repoID: 5, repoName: "repo", maxPerPage: 10}
			return downloader.GetPullRequests(1, 10)
		},
		"OneDev": func(t *testing.T) ([]*base.PullRequest, bool, error) {
			serverURL := serveMigrationSource(t, map[string]string{
				"/api/pull-requests": `[
					{"id":1,"number":1,"submitterId":1,"sourceBranch":"feature","targetBranch":"main","sourceProjectId":5,"targetProjectId":5},
					{"id":2,"number":2,"submitterId":1,"sourceBranch":"feature","targetBranch":"main","sourceProjectId":6,"targetProjectId":5}
				]`,
				"/api/pull-requests/1/merge-preview": `{}`,
				"/api/pull-requests/2/merge-preview": `{}`,
				"/api/users/1":                       `{"id":1,"name":"author"}`,
			})
			baseURL, err := url.Parse(serverURL)
			require.NoError(t, err)
			return NewOneDevDownloader(t.Context(), baseURL, "", "", "repo").GetPullRequests(1, 10)
		},
		"Pagure": func(t *testing.T) ([]*base.PullRequest, bool, error) {
			serverURL := serveMigrationSource(t, map[string]string{
				"/api/0/repo/pull-requests": `{"pagination":{"next":null},"requests":[
					{"id":1,"status":"Open","user":{"name":"author"},"branch":"main","branch_from":"feature","commit_start":"start","project":{"full_url":"{{server}}/repo"},"repo_from":{"full_url":"{{server}}/repo"}},
					{"id":2,"status":"Open","user":{"name":"author"},"branch":"main","branch_from":"feature","commit_start":"start","project":{"full_url":"{{server}}/repo"},"repo_from":{"full_url":"{{server}}/fork/author/repo"}},
					{"id":3,"status":"Open","user":{"name":"author"},"branch":"main","branch_from":"feature","commit_start":"start"}
				]}`,
				"/api/0/repo/c/start/info": `{"parent_ids":["65f1bf27bc3bf70f64657658635e66094edbcb4d"]}`,
			})
			baseURL, err := url.Parse(serverURL)
			require.NoError(t, err)
			return NewPagureDownloader(t.Context(), baseURL, "", "repo").GetPullRequests(1, 10)
		},
	} {
		t.Run(name, func(t *testing.T) {
			prs, _, err := getPullRequests(t)
			require.NoError(t, err)
			require.GreaterOrEqual(t, len(prs), 2)
			assert.EqualValues(t, issues_model.PullRequestFlowGithub, prs[0].Flow)
			for _, pr := range prs[1:] {
				assert.EqualValues(t, issues_model.PullRequestFlowAGit, pr.Flow)
			}
		})
	}
}
