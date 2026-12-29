// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package pull

import (
	"testing"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/perm"
	access_model "forgejo.org/models/perm/access"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsUserAllowedToUpdateBaseAccess(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	pull := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 3})
	require.NoError(t, db.Insert(t.Context(), &repo_model.RepoUnit{
		RepoID: pull.HeadRepoID,
		Type:   unit.TypePullRequests,
		Config: &repo_model.PullRequestsConfig{AllowRebaseUpdate: true},
	}))
	require.NoError(t, pull.LoadBaseRepo(t.Context()))
	require.NoError(t, pull.LoadHeadRepo(t.Context()))

	headOwner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: pull.HeadRepo.OwnerID})
	headRepoPerm, err := access_model.GetUserRepoPermission(t.Context(), pull.HeadRepo, headOwner)
	require.NoError(t, err)

	for _, tc := range []struct {
		name     string
		codeMode perm.AccessMode
		allowed  bool
	}{
		{"Code is readable", perm.AccessModeRead, true},
		{"Code isn't readable", perm.AccessModeNone, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseRepoPerm := access_model.Permission{
				AccessMode: perm.AccessModeRead,
				UnitsMode: map[unit.Type]perm.AccessMode{
					unit.TypeCode:         tc.codeMode,
					unit.TypePullRequests: perm.AccessModeRead,
				},
			}

			mergeAllowed, rebaseAllowed, err := IsUserAllowedToUpdate(t.Context(), pull, headOwner, headRepoPerm, baseRepoPerm)
			require.NoError(t, err)
			assert.Equal(t, tc.allowed, mergeAllowed)
			assert.Equal(t, tc.allowed, rebaseAllowed)
		})
	}
}
