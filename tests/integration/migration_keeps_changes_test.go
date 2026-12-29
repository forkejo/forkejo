// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"path/filepath"
	"testing"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/migration"
	"forgejo.org/modules/structs"
	"forgejo.org/modules/util"
	"forgejo.org/services/migrations"
	repo_service "forgejo.org/services/repository"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrationKeepsChanges(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	source := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})

	for _, isMirror := range []bool{false, true} {
		t.Run(fmt.Sprintf("Made private during the migration, mirror %t", isMirror), func(t *testing.T) {
			opts := migration.MigrateOptions{
				RepoName:  fmt.Sprintf("migration-keeps-changes-%t", isMirror),
				CloneAddr: source.RepoPath(),
				Mirror:    isMirror,
				Releases:  true,
			}
			repo, err := repo_service.CreateRepositoryDirectly(t.Context(), user, user, repo_service.CreateRepoOptions{
				Name:          opts.RepoName,
				DefaultBranch: source.DefaultBranch,
				IsMirror:      isMirror,
				Status:        repo_model.RepositoryBeingMigrated,
			})
			require.NoError(t, err)
			require.NoError(t, repo_model.UpdateRepositoryCols(t.Context(), &repo_model.Repository{
				ID:          repo.ID,
				IsPrivate:   true,
				Description: "Changed during the migration",
			}, "is_private", "description"))

			_, err = repo_service.MigrateRepositoryGitData(t.Context(), user, repo, opts, nil)
			require.NoError(t, err)

			migrated := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: repo.ID})
			assert.True(t, migrated.IsPrivate)
			assert.Equal(t, "Changed during the migration", migrated.Description)
			assert.Equal(t, isMirror, migrated.IsMirror)
			assert.False(t, migrated.IsEmpty)
			assert.Positive(t, migrated.Size)

			exported, err := util.IsExist(filepath.Join(migrated.RepoPath(), "git-daemon-export-ok"))
			require.NoError(t, err)
			assert.False(t, exported)
		})
	}

	t.Run("Owner made private during the migration", func(t *testing.T) {
		repo, err := repo_service.CreateRepositoryDirectly(t.Context(), user, user, repo_service.CreateRepoOptions{
			Name:          "migration-private-owner",
			DefaultBranch: source.DefaultBranch,
			Status:        repo_model.RepositoryBeingMigrated,
		})
		require.NoError(t, err)
		setVisibility := func(visibility structs.VisibleType) {
			require.NoError(t, user_model.UpdateUserCols(t.Context(), &user_model.User{ID: user.ID, Visibility: visibility}, "visibility"))
		}
		setVisibility(structs.VisibleTypePrivate)
		defer setVisibility(user.Visibility)

		_, err = repo_service.MigrateRepositoryGitData(t.Context(), user, repo, migration.MigrateOptions{
			RepoName:  repo.Name,
			CloneAddr: source.RepoPath(),
			Releases:  true,
		}, nil)
		require.NoError(t, err)

		exported, err := util.IsExist(filepath.Join(repo.RepoPath(), "git-daemon-export-ok"))
		require.NoError(t, err)
		assert.False(t, exported)
	})

	t.Run("Description and website of the source are saved", func(t *testing.T) {
		repo, err := repo_service.CreateRepositoryDirectly(t.Context(), user, user, repo_service.CreateRepoOptions{
			Name:   "migration-saves-description",
			Status: repo_model.RepositoryBeingMigrated,
		})
		require.NoError(t, err)

		uploader := migrations.NewGiteaLocalUploader(t.Context(), user, user.Name, repo.Name)
		defer uploader.Close()
		require.NoError(t, uploader.CreateRepo(&migration.Repository{
			CloneURL:      source.RepoPath(),
			DefaultBranch: source.DefaultBranch,
			Description:   "Description of the source",
			Website:       "https://example.com",
		}, migration.MigrateOptions{
			MigrateToRepoID: repo.ID,
			Releases:        true,
		}))

		migrated := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: repo.ID})
		assert.Equal(t, "Description of the source", migrated.Description)
		assert.Equal(t, "https://example.com", migrated.Website)
		assert.Equal(t, source.DefaultBranch, migrated.DefaultBranch)
	})
}
