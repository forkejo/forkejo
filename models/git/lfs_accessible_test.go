// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package git

import (
	"fmt"
	"testing"

	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/lfs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLFSObjectAccessible(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	for _, tt := range []struct {
		description        string
		repoID             int64
		readers, forbidden []int64
	}{
		{"public repository", 54, []int64{1, 4}, []int64{29}},
		{"public repository without code unit", 50, []int64{1}, []int64{2}},
		{"private repository", 2, []int64{1, 2}, []int64{4}},
		{"private repository with a team that can only read issues", 24, []int64{1, 15, 20}, []int64{2, 4}},
	} {
		t.Run(tt.description, func(t *testing.T) {
			pointer := lfs.Pointer{Oid: fmt.Sprintf("%064d", tt.repoID), Size: 6}
			_, err := NewLFSMetaObject(t.Context(), tt.repoID, pointer)
			require.NoError(t, err)

			check := func(userID int64, expected bool) {
				user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: userID})
				accessible, err := LFSObjectAccessible(t.Context(), user, pointer.Oid)
				require.NoError(t, err)
				assert.Equal(t, expected, accessible, "user %d", userID)

				err = LFSAutoAssociate(t.Context(), []*LFSMetaObject{{Pointer: pointer}}, user, 1)
				link := &LFSMetaObject{RepositoryID: 1, Pointer: lfs.Pointer{Oid: pointer.Oid}}
				if expected {
					require.NoError(t, err, "user %d", userID)
					unittest.AssertExistsAndLoadBean(t, link)
					_, err = db.GetEngine(t.Context()).Delete(link)
					require.NoError(t, err)
				} else {
					require.Error(t, err, "user %d", userID)
					unittest.AssertNotExistsBean(t, link)
				}
			}
			for _, id := range tt.readers {
				check(id, true)
			}
			for _, id := range tt.forbidden {
				check(id, false)
			}
		})
	}
}
