// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	actions_model "forgejo.org/models/actions"
	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	actions_service "forgejo.org/services/actions"
	migrations_allowlist "forgejo.org/services/migrations/allowlist"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActionsMigratedForkPullRequest(t *testing.T) {
	if !setting.Database.Type.IsSQLite3() {
		// mock repo runner only supported on SQLite testing
		t.Skip()
	}

	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		defer test.MockVariableValueWithReset(&setting.Migrations.AllowLocalNetworks, true, func() { require.NoError(t, migrations_allowlist.Init()) })()
		defer test.MockVariableValue(&setting.Migrations.AllowUnencrypted, true)()
		defer test.MockVariableValue(&setting.AppVer, "1.16.0")()

		const (
			owner    = "user2"
			author   = "user5"
			source   = "migration-source"
			target   = "migration-target"
			fork     = "migration-fork"
			workflow = "on:\n  pull_request:\n    types: [opened, edited]\njobs:\n  test:\n    runs-on: docker\n    steps:\n      - run: echo ${{ secrets.TARGET_SECRET }}\n"
		)
		ownerToken := getUserToken(t, owner, auth_model.AccessTokenScopeAll)
		authorToken := getUserToken(t, author, auth_model.AccessTokenScopeAll)
		request := func(token, method, path string, body any, status int, result any) {
			t.Helper()
			resp := MakeRequest(t, NewRequestWithJSON(t, method, "/api/v1/"+path, body).AddTokenAuth(token), status)
			if result != nil {
				DecodeJSON(t, resp, result)
			}
		}

		request(ownerToken, "POST", "user/repos", &api.CreateRepoOption{Name: source, AutoInit: true, DefaultBranch: "main"}, http.StatusCreated, nil)
		forkName := fork
		request(authorToken, "POST", fmt.Sprintf("repos/%s/%s/forks", owner, source), &api.CreateForkOption{Name: &forkName}, http.StatusAccepted, nil)
		request(authorToken, "POST", fmt.Sprintf("repos/%s/%s/contents/.forgejo/workflows/test.yml", author, fork), &api.CreateFileOptions{
			FileOptions:   api.FileOptions{BranchName: "main", NewBranchName: "feature", Message: "add workflow"},
			ContentBase64: base64.StdEncoding.EncodeToString([]byte(workflow)),
		}, http.StatusCreated, nil)
		var sourcePull api.PullRequest
		request(authorToken, "POST", fmt.Sprintf("repos/%s/%s/pulls", owner, source), &api.CreatePullRequestOption{
			Title: "feature", Base: "main", Head: author + ":feature",
		}, http.StatusCreated, &sourcePull)

		request(ownerToken, "POST", "repos/migrate", &api.MigrateRepoOptions{
			CloneAddr: u.String() + owner + "/" + source, Service: "forgejo", AuthToken: ownerToken,
			RepoOwner: owner, RepoName: target, Issues: true, PullRequests: true,
		}, http.StatusCreated, nil)
		hasActions := true
		request(ownerToken, "PATCH", fmt.Sprintf("repos/%s/%s", owner, target), &api.EditRepoOption{HasActions: &hasActions}, http.StatusOK, nil)
		request(ownerToken, "PUT", fmt.Sprintf("repos/%s/%s/actions/secrets/TARGET_SECRET", owner, target), &api.CreateOrUpdateSecretOption{Data: "target-secret"}, http.StatusCreated, nil)
		request(ownerToken, "GET", fmt.Sprintf("repos/%s/%s/branches/%s/feature", owner, target, author), nil, http.StatusNotFound, nil)

		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerName: owner, Name: target})
		pull := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, Index: sourcePull.Index})
		runner := newMockRunner()
		runner.registerAsRepoRunner(t, owner, target, "mock-runner", []string{"docker"})

		request(authorToken, "PATCH", fmt.Sprintf("repos/%s/%s/pulls/%d", owner, target, pull.Index), &api.EditPullRequestOption{Title: "changed"}, http.StatusCreated, nil)

		run := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{RepoID: repo.ID})
		assert.True(t, run.IsForkPullRequest)
		assert.True(t, run.NeedApproval)
		require.Nil(t, runner.maybeFetchTask(t), "the workflow of a fork must not run without approval")

		require.NoError(t, actions_service.UpdateTrustedWithPullRequest(t.Context(), repo.OwnerID, pull, actions_service.UserTrustedOnce))
		task := runner.fetchTask(t)
		assert.NotContains(t, task.Secrets, "TARGET_SECRET")
		runner.succeedAtTask(t, task)
	})
}

func TestAGitPushToMigratedPullRequest(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		ownerToken := getUserToken(t, "user2", auth_model.AccessTokenScopeAll)
		var apiRepo api.Repository
		DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/user/repos", &api.CreateRepoOption{
			Name: "migrated-agit", AutoInit: true, DefaultBranch: "main",
		}).AddTokenAuth(ownerToken), http.StatusCreated), &apiRepo)
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: apiRepo.ID})

		cloneURL := *u
		cloneURL.Path = repo.FullName() + ".git"
		cloneURL.User = url.UserPassword("user5", userPassword)
		path := t.TempDir()
		doGitClone(path, &cloneURL)(t)
		doGitCreateBranch(path, "topic")(t)
		doGitAddSomeCommits(path, "topic")(t)
		push := func() error {
			_, _, err := git.NewCommand(t.Context(), "push", "-o", "force-push=true", "origin", "topic:refs/for/main/topic").RunStdString(&git.RunOpts{Dir: path})
			if err != nil {
				return err
			}
			return nil
		}
		require.NoError(t, push())

		// The author of the pull request had the name of the pusher on the other forge.
		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, Flow: issues_model.PullRequestFlowAGit})
		_, err := db.GetEngine(t.Context()).Exec("UPDATE issue SET poster_id = ?, original_author = ?, original_author_id = ? WHERE id = ?",
			user_model.GhostUserID, "user5", 1234, pr.IssueID)
		require.NoError(t, err)
		headBefore, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), pr.GetGitRefName())
		require.NoError(t, err)

		doGitAddSomeCommits(path, "topic")(t)
		require.ErrorContains(t, push(), "used by a pull request of another user")
		headAfter, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), pr.GetGitRefName())
		require.NoError(t, err)
		assert.Equal(t, headBefore, headAfter)
	})
}
