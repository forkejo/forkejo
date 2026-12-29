// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	assertSignedIn := func(t *testing.T, session *TestSession) {
		t.Helper()
		session.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusOK)
	}
	assertSignedOut := func(t *testing.T, session *TestSession) {
		t.Helper()
		resp := session.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusSeeOther)
		assert.Equal(t, "/user/login", test.RedirectURL(resp))
	}

	t.Run("Changed in the settings", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		session := loginUser(t, "user2")
		otherSession := loginUser(t, "user2")
		sessionOfOtherUser := loginUser(t, "user8")
		oldCookie := session.GetCookie(setting.SessionConfig.CookieName)
		require.NotNil(t, oldCookie)

		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/settings/account", map[string]string{
			"old_password": userPassword,
			"password":     "changed-password",
			"retype":       "changed-password",
		}), http.StatusSeeOther)

		assertSignedIn(t, session)
		assertSignedIn(t, sessionOfOtherUser)
		assertSignedOut(t, otherSession)

		copiedSession := emptyTestSession(t)
		copiedSession.SetCookie(oldCookie)
		assertSignedOut(t, copiedSession)
	})

	t.Run("Changed by an administrator", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		oldSession := loginUser(t, "user4")
		changePassword := func(t *testing.T, session *TestSession, password string) string {
			t.Helper()
			return test.RedirectURL(session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/settings/change_password", map[string]string{
				"password": password,
				"retype":   password,
			}), http.StatusSeeOther))
		}

		MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/admin/users/user4", map[string]any{
			"password":             "temporary-password",
			"must_change_password": true,
		}).AddTokenAuth(getUserToken(t, "user1", auth_model.AccessTokenScopeWriteAdmin)), http.StatusOK)

		assert.Equal(t, "/user/login", changePassword(t, oldSession, "password-of-old-session"))

		session := loginUserWithPassword(t, "user4", "temporary-password")
		otherSession := loginUserWithPassword(t, "user4", "temporary-password")
		assert.Equal(t, "/", changePassword(t, session, "chosen-password"))
		assertSignedIn(t, session)
		assertSignedOut(t, otherSession)
	})

	t.Run("Reset by email", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})
		oldSession := loginUser(t, user.Name)
		code, err := user.GenerateEmailAuthorizationCode(t.Context(), auth_model.PasswordReset)
		require.NoError(t, err)

		session := emptyTestSession(t)
		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/recover_account", map[string]string{
			"code":     code,
			"password": "reset-password",
		}), http.StatusSeeOther)

		assertSignedIn(t, session)
		assertSignedOut(t, oldSession)
	})
}
