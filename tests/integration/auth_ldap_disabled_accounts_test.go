// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/optional"
	"forgejo.org/services/auth"
	"forgejo.org/services/auth/source/ldap"
	user_service "forgejo.org/services/user"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLDAPUserSyncDisabledAccounts(t *testing.T) {
	if skipLDAPTests() {
		t.Skip()
		return
	}
	defer tests.PrepareTestEnv(t)()
	addAuthSourceLDAP(t, "", "", "", "(cn=git)")

	source := unittest.AssertExistsAndLoadBean(t, &auth_model.Source{Name: "ldap"})
	syncGroup := func(groupFilter string) {
		source.Cfg.(*ldap.Source).GroupFilter = groupFilter
		require.NoError(t, auth_model.UpdateSource(t.Context(), source))
		require.NoError(t, auth.SyncExternalUsers(t.Context(), true))
	}
	isActive := func(name string) bool {
		return unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: name}).IsActive
	}

	syncGroup("(cn=git)")
	assert.True(t, isActive("fry"))
	assert.True(t, isActive("professor"))

	fry := unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: "fry"})
	require.NoError(t, user_service.UpdateUser(t.Context(), fry, &user_service.UpdateOptions{IsActive: optional.Some(false)}))

	syncGroup("(cn=ship_crew)")
	assert.False(t, isActive("fry"))
	assert.False(t, isActive("professor"))

	syncGroup("(cn=git)")
	assert.False(t, isActive("fry"))
	assert.True(t, isActive("professor"))
}
