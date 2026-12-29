// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package method

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/services/auth"

	"code.forgejo.org/go-chi/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionVerifyPasswordChange(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	verify := func(values map[string]any) auth.MethodOutput {
		sess := session.NewMemStore("test")
		for key, value := range values {
			require.NoError(t, sess.Set(key, value))
		}
		return (&Session{}).Verify(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder(), sess)
	}

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	oldSession := map[string]any{"uid": user.ID, "passwordSalt": user.Salt}
	assert.IsType(t, &auth.AuthenticationSuccess{}, verify(oldSession))
	assert.IsType(t, &auth.AuthenticationNotAttempted{}, verify(map[string]any{"uid": user.ID}))

	require.NoError(t, user.SetPassword("new-password"))
	require.NoError(t, user_model.UpdateUserCols(t.Context(), user, "passwd", "passwd_hash_algo", "salt"))
	assert.IsType(t, &auth.AuthenticationNotAttempted{}, verify(oldSession))
	assert.IsType(t, &auth.AuthenticationSuccess{}, verify(map[string]any{"uid": user.ID, "passwordSalt": user.Salt}))

	user.Passwd, user.PasswdHashAlgo, user.Salt = "", "", ""
	require.NoError(t, user_model.UpdateUserCols(t.Context(), user, "passwd", "passwd_hash_algo", "salt"))
	assert.IsType(t, &auth.AuthenticationSuccess{}, verify(map[string]any{"uid": user.ID}), "account without a password")
}
