// Copyright 2024 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package user

import (
	"fmt"
	"path/filepath"
	"testing"

	"forgejo.org/models/db"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	password_module "forgejo.org/modules/auth/password"
	"forgejo.org/modules/optional"
	repo_module "forgejo.org/modules/repository"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	"forgejo.org/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateUser(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	admin := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})

	require.Error(t, UpdateUser(db.DefaultContext, admin, &UpdateOptions{
		IsAdmin: optional.Some(false),
	}))

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 28})

	opts := &UpdateOptions{
		KeepEmailPrivate:             optional.Some(false),
		FullName:                     optional.Some("Changed Name"),
		Website:                      optional.Some("https://gitea.com/"),
		Location:                     optional.Some("location"),
		Description:                  optional.Some("description"),
		AllowGitHook:                 optional.Some(true),
		AllowImportLocal:             optional.Some(true),
		MaxRepoCreation:              optional.Some(10),
		IsRestricted:                 optional.Some(true),
		IsActive:                     optional.Some(false),
		IsAdmin:                      optional.Some(true),
		Visibility:                   optional.Some(structs.VisibleTypePrivate),
		KeepActivityPrivate:          optional.Some(true),
		Language:                     optional.Some("lang"),
		Theme:                        optional.Some("forgejo-dark"),
		DiffViewStyle:                optional.Some("split"),
		AllowCreateOrganization:      optional.Some(false),
		EmailNotificationsPreference: optional.Some("disabled"),
		SetLastLogin:                 true,
	}
	require.NoError(t, UpdateUser(db.DefaultContext, user, opts))

	assert.Equal(t, opts.KeepEmailPrivate.ValueOrZeroValue(), user.KeepEmailPrivate)
	assert.Equal(t, opts.FullName.ValueOrZeroValue(), user.FullName)
	assert.Equal(t, opts.Website.ValueOrZeroValue(), user.Website)
	assert.Equal(t, opts.Location.ValueOrZeroValue(), user.Location)
	assert.Equal(t, opts.Description.ValueOrZeroValue(), user.Description)
	assert.Equal(t, opts.AllowGitHook.ValueOrZeroValue(), user.AllowGitHook)
	assert.Equal(t, opts.AllowImportLocal.ValueOrZeroValue(), user.AllowImportLocal)
	assert.Equal(t, opts.MaxRepoCreation.ValueOrZeroValue(), user.MaxRepoCreation)
	assert.Equal(t, opts.IsRestricted.ValueOrZeroValue(), user.IsRestricted)
	assert.Equal(t, opts.IsActive.ValueOrZeroValue(), user.IsActive)
	assert.Equal(t, opts.IsAdmin.ValueOrZeroValue(), user.IsAdmin)
	assert.Equal(t, opts.Visibility.ValueOrZeroValue(), user.Visibility)
	assert.Equal(t, opts.KeepActivityPrivate.ValueOrZeroValue(), user.KeepActivityPrivate)
	assert.Equal(t, opts.Language.ValueOrZeroValue(), user.Language)
	assert.Equal(t, opts.Theme.ValueOrZeroValue(), user.Theme)
	assert.Equal(t, opts.DiffViewStyle.ValueOrZeroValue(), user.DiffViewStyle)
	assert.Equal(t, opts.AllowCreateOrganization.ValueOrZeroValue(), user.AllowCreateOrganization)
	assert.Equal(t, opts.EmailNotificationsPreference.ValueOrZeroValue(), user.EmailNotificationsPreference)

	user = unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 28})
	assert.Equal(t, opts.KeepEmailPrivate.ValueOrZeroValue(), user.KeepEmailPrivate)
	assert.Equal(t, opts.FullName.ValueOrZeroValue(), user.FullName)
	assert.Equal(t, opts.Website.ValueOrZeroValue(), user.Website)
	assert.Equal(t, opts.Location.ValueOrZeroValue(), user.Location)
	assert.Equal(t, opts.Description.ValueOrZeroValue(), user.Description)
	assert.Equal(t, opts.AllowGitHook.ValueOrZeroValue(), user.AllowGitHook)
	assert.Equal(t, opts.AllowImportLocal.ValueOrZeroValue(), user.AllowImportLocal)
	assert.Equal(t, opts.MaxRepoCreation.ValueOrZeroValue(), user.MaxRepoCreation)
	assert.Equal(t, opts.IsRestricted.ValueOrZeroValue(), user.IsRestricted)
	assert.Equal(t, opts.IsActive.ValueOrZeroValue(), user.IsActive)
	assert.Equal(t, opts.IsAdmin.ValueOrZeroValue(), user.IsAdmin)
	assert.Equal(t, opts.Visibility.ValueOrZeroValue(), user.Visibility)
	assert.Equal(t, opts.KeepActivityPrivate.ValueOrZeroValue(), user.KeepActivityPrivate)
	assert.Equal(t, opts.Language.ValueOrZeroValue(), user.Language)
	assert.Equal(t, opts.Theme.ValueOrZeroValue(), user.Theme)
	assert.Equal(t, opts.DiffViewStyle.ValueOrZeroValue(), user.DiffViewStyle)
	assert.Equal(t, opts.AllowCreateOrganization.ValueOrZeroValue(), user.AllowCreateOrganization)
	assert.Equal(t, opts.EmailNotificationsPreference.ValueOrZeroValue(), user.EmailNotificationsPreference)
}

func testUpdateAuth(t *testing.T, doUpdate func(u *user_model.User, o *UpdateAuthOptions) error) {
	require.NoError(t, unittest.PrepareTestDatabase())

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 28})
	userCopy := *user

	require.NoError(t, doUpdate(user, &UpdateAuthOptions{
		LoginName: optional.Some("new-login"),
	}))
	assert.Equal(t, "new-login", user.LoginName)

	require.NoError(t, doUpdate(user, &UpdateAuthOptions{
		Password:           optional.Some("%$DRZUVB576tfzgu"),
		MustChangePassword: optional.Some(true),
	}))
	assert.True(t, user.MustChangePassword)
	assert.NotEqual(t, userCopy.Passwd, user.Passwd)
	assert.NotEqual(t, userCopy.Salt, user.Salt)

	require.NoError(t, doUpdate(user, &UpdateAuthOptions{
		ProhibitLogin: optional.Some(true),
	}))
	assert.True(t, user.ProhibitLogin)

	require.ErrorIs(t, doUpdate(user, &UpdateAuthOptions{
		Password: optional.Some("aaaa"),
	}), password_module.ErrMinLength)
}

func TestUpdateAuth(t *testing.T) {
	testUpdateAuth(t, func(user *user_model.User, options *UpdateAuthOptions) error {
		return UpdateAuth(db.DefaultContext, user, options)
	})
}

func TestUpdateAuthByAdmin(t *testing.T) {
	testUpdateAuth(t, func(user *user_model.User, options *UpdateAuthOptions) error {
		return AdminUpdateAuth(db.DefaultContext, user, options)
	})
}

func TestUpdateUserFromSync(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 28})
	for i, step := range []struct {
		fromSync, active, expected bool
	}{
		{fromSync: true, active: false, expected: false},
		{fromSync: true, active: true, expected: true},
		{fromSync: false, active: false, expected: false},
		{fromSync: true, active: false, expected: false},
		{fromSync: true, active: true, expected: false},
		{fromSync: false, active: true, expected: true},
	} {
		fullName := fmt.Sprintf("Update %d", i)
		require.NoError(t, UpdateUser(t.Context(), user, &UpdateOptions{
			FullName: optional.Some(fullName),
			IsActive: optional.Some(step.active),
			FromSync: step.fromSync,
		}))

		user = unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 28})
		assert.Equal(t, step.expected, user.IsActive, fullName)
		assert.Equal(t, fullName, user.FullName)
	}
}

func TestUpdateUserVisibilityUpdatesDaemonExport(t *testing.T) {
	unittest.PrepareTestEnv(t)
	defer test.MockVariableValue(&setting.Database.IterateBufferSize, 1)()

	owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 12})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 10, OwnerID: owner.ID}, "is_private = false")
	require.NoError(t, repo_module.CheckDaemonExportOK(t.Context(), repo))

	for _, visibility := range []structs.VisibleType{structs.VisibleTypeLimited, structs.VisibleTypePublic, structs.VisibleTypePrivate} {
		require.NoError(t, UpdateUser(t.Context(), owner, &UpdateOptions{Visibility: optional.Some(visibility)}))

		exported, err := util.IsExist(filepath.Join(repo.RepoPath(), "git-daemon-export-ok"))
		require.NoError(t, err)
		assert.Equal(t, visibility.IsPublic(), exported, visibility.String())
	}
}
