// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/url"
	"strings"
	"testing"

	activities_model "forgejo.org/models/activities"
	"forgejo.org/models/db"
	git_model "forgejo.org/models/git"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	repo_service "forgejo.org/services/repository"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitPushOptionVisibility(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		admin := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1, IsAdmin: true})
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		require.False(t, owner.IsAdmin)

		createRepository := func(t *testing.T, isPrivate bool) (*repo_model.Repository, string) {
			t.Helper()
			repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{IsPrivate: isPrivate})
			gitPath := t.TempDir()
			doGitInitTestRepository(gitPath, git.Sha1ObjectFormat)(t)
			for _, pusher := range []*user_model.User{admin, owner} {
				remote := *u
				remote.Path = repo.FullName() + ".git"
				remote.User = url.UserPassword(pusher.LowerName, userPassword)
				doGitAddRemote(gitPath, pusher.LowerName, &remote)(t)
			}
			return repo, gitPath
		}
		reload := func(t *testing.T, repo *repo_model.Repository) *repo_model.Repository {
			t.Helper()
			repo = unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: repo.ID})
			require.NoError(t, repo.LoadOwner(t.Context()))
			return repo
		}

		t.Run("Force private", func(t *testing.T) {
			defer test.MockVariableValue(&setting.Repository.ForcePrivate, true)()

			t.Run("Owner can't make a private repository public", func(t *testing.T) {
				repo, gitPath := createRepository(t, true)

				stderr := doGitPushTestRepositoryFail(t, gitPath, owner.LowerName, "master", "-o", "repo.private=false")
				assert.Contains(t, stderr, "Forgejo: options validation failed: cannot change private repository to public")

				assert.True(t, reload(t, repo).IsPrivate)
				unittest.AssertNotExistsBean(t, &git_model.Branch{RepoID: repo.ID})
			})

			t.Run("Site admin can make a private repository public", func(t *testing.T) {
				repo, gitPath := createRepository(t, true)

				doGitPushTestRepository(gitPath, admin.LowerName, "master", "-o", "repo.private=false")(t)

				assert.False(t, reload(t, repo).IsPrivate)
			})

			t.Run("Owner can make a public repository private", func(t *testing.T) {
				repo, gitPath := createRepository(t, false)

				doGitPushTestRepository(gitPath, owner.LowerName, "master", "-o", "repo.private=false")(t)
				assert.False(t, reload(t, repo).IsPrivate)

				doGitCreateBranch(gitPath, "private")(t)
				doGitPushTestRepository(gitPath, owner.LowerName, "private", "-o", "repo.private=true")(t)
				assert.True(t, reload(t, repo).IsPrivate)
			})
		})

		t.Run("Push is processed if the repository can't be updated", func(t *testing.T) {
			if !setting.Database.Type.IsSQLite3() {
				t.Skip("the trigger is written for SQLite")
			}
			repo, gitPath := createRepository(t, false)
			_, err := db.GetEngine(t.Context()).Exec("CREATE TRIGGER test_fail_private BEFORE UPDATE ON repository WHEN NEW.is_private <> OLD.is_private BEGIN SELECT RAISE(ABORT, 'test'); END")
			require.NoError(t, err)
			defer func() {
				_, err := db.GetEngine(t.Context()).Exec("DROP TRIGGER test_fail_private")
				require.NoError(t, err)
			}()

			stderr := new(strings.Builder)
			require.NoError(t, git.NewCommand(t.Context(), "push", "-o", "repo.private=true").
				AddDynamicArguments(owner.LowerName, "master").
				Run(&git.RunOpts{Dir: gitPath, Stderr: stderr}))
			assert.Contains(t, stderr.String(), "its options could not be applied")

			assert.False(t, reload(t, repo).IsPrivate)
			unittest.AssertExistsAndLoadBean(t, &git_model.Branch{RepoID: repo.ID, Name: "master"})
		})

		t.Run("Forks, stars and activities follow the visibility", func(t *testing.T) {
			repo, gitPath := createRepository(t, false)
			doGitPushTestRepository(gitPath, owner.LowerName, "master")(t)

			forker := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})
			fork, err := repo_service.ForkRepositoryAndUpdates(t.Context(), forker, forker, repo_service.ForkRepoOptions{
				BaseRepo: reload(t, repo),
				Name:     "push-option-visibility-fork",
			})
			require.NoError(t, err)
			require.False(t, fork.IsPrivate)
			require.NoError(t, repo_model.StarRepo(t.Context(), forker.ID, repo.ID, true))
			unittest.AssertExistsAndLoadBean(t, &activities_model.Action{RepoID: repo.ID}, "is_private = false")

			doGitCreateBranch(gitPath, "private")(t)
			doGitPushTestRepository(gitPath, owner.LowerName, "private", "-o", "repo.private=true")(t)

			repo = reload(t, repo)
			assert.True(t, repo.IsPrivate)
			assert.Zero(t, repo.NumStars)
			assert.False(t, repo_model.IsStaring(t.Context(), forker.ID, repo.ID))
			assert.True(t, reload(t, fork).IsPrivate)
			unittest.AssertNotExistsBean(t, &activities_model.Action{RepoID: repo.ID}, "is_private = false")

			doGitCreateBranch(gitPath, "public")(t)
			doGitPushTestRepository(gitPath, owner.LowerName, "public", "-o", "repo.private=false")(t)

			assert.False(t, reload(t, repo).IsPrivate)
			assert.False(t, reload(t, fork).IsPrivate)
		})

		t.Run("First push", func(t *testing.T) {
			repo, gitPath := createRepository(t, false)

			doGitPushTestRepository(gitPath, owner.LowerName, "master", "-o", "repo.private=true", "-o", "repo.template=true")(t)

			repo = reload(t, repo)
			assert.True(t, repo.IsPrivate)
			assert.True(t, repo.IsTemplate)
			assert.False(t, repo.IsEmpty)
			assert.Equal(t, "master", repo.DefaultBranch)
		})
	})
}
