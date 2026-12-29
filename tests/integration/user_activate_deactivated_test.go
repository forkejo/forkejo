// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/cache"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/modules/translation"
	"forgejo.org/services/mailer"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserActivateDeactivated(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.Service.RegisterEmailConfirm, true)()

	sentMails := 0
	defer test.MockVariableValue(&mailer.SendAsync, func(msgs ...*mailer.Message) {
		sentMails += len(msgs)
	})()

	adminToken := getUserToken(t, "user1", auth_model.AccessTokenScopeWriteAdmin)
	editAsAdmin := func(t *testing.T, name string, options map[string]any) {
		t.Helper()
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/admin/users/"+name, options).AddTokenAuth(adminToken), http.StatusOK)
	}
	signUp := func(t *testing.T, name string) *user_model.User {
		t.Helper()
		MakeRequest(t, NewRequestWithValues(t, "POST", "/user/sign_up", map[string]string{
			"user_name": name,
			"email":     name + "@example.com",
			"password":  userPassword,
			"retype":    userPassword,
		}), http.StatusOK)
		return unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: name}, "is_active = false")
	}
	activationCode := func(t *testing.T, user *user_model.User) string {
		t.Helper()
		code, err := user.GenerateEmailAuthorizationCode(t.Context(), auth_model.UserActivation)
		require.NoError(t, err)
		return code
	}

	assertProhibited := func(t *testing.T, session *TestSession, req *RequestWrapper) {
		t.Helper()
		resp := session.MakeRequest(t, req, http.StatusOK)
		assert.Contains(t, resp.Body.String(), translation.NewLocale("en-US").TrString("auth.prohibit_login_desc"))
	}
	assertStaysDeactivated := func(t *testing.T, session *TestSession, user *user_model.User, code string) {
		t.Helper()
		sentMails = 0

		assertProhibited(t, session, NewRequest(t, "GET", "/user/activate"))
		assertProhibited(t, session, NewRequestWithValues(t, "POST", "/user/activate", map[string]string{"code": code, "password": userPassword}))

		assert.Zero(t, sentMails)
		unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: user.ID}, "is_active = false")
	}
	assertCanActivate := func(t *testing.T, user *user_model.User) {
		t.Helper()

		session := loginUser(t, user.Name)
		sentMails = 0
		cache.Remove("MailResendLimit_" + user.LowerName)
		session.MakeRequest(t, NewRequest(t, "GET", "/user/activate"), http.StatusOK)
		assert.Equal(t, 1, sentMails)

		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/activate", map[string]string{
			"code":     activationCode(t, user),
			"password": userPassword,
		}), http.StatusSeeOther)
		unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: user.ID}, "is_active = true")
	}

	t.Run("Confirmed address", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		session := loginUser(t, user.Name)
		code := activationCode(t, user)
		editAsAdmin(t, user.Name, map[string]any{"active": false})
		assertStaysDeactivated(t, session, user, code)
	})

	t.Run("Unconfirmed address", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := signUp(t, "activated-by-admin")
		session := loginUser(t, user.Name)
		code := activationCode(t, user)
		editAsAdmin(t, user.Name, map[string]any{"active": true})
		unittest.AssertExistsAndLoadBean(t, &user_model.EmailAddress{UID: user.ID}, "is_activated = false")
		editAsAdmin(t, user.Name, map[string]any{"active": false})
		assertStaysDeactivated(t, session, user, code)
	})

	t.Run("Deactivated by an earlier version", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		session := loginUser(t, user.Name)
		user.IsActive = false
		require.NoError(t, user_model.UpdateUserCols(t.Context(), user, "is_active"))
		assertStaysDeactivated(t, session, user, activationCode(t, user))
	})

	t.Run("Changed address", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 8})
		session := loginUser(t, user.Name)
		editAsAdmin(t, user.Name, map[string]any{"active": false})

		assertProhibited(t, session, NewRequestWithValues(t, "POST", "/user/activate", map[string]string{"email": "changed@example.com"}))
		unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: user.ID, Email: user.Email})
	})

	t.Run("Address of a pending account changed by an admin", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := signUp(t, "pending")
		session := loginUser(t, user.Name)
		oldCode := activationCode(t, user)
		editAsAdmin(t, user.Name, map[string]any{"email": "corrected@example.com", "active": false})

		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/activate", map[string]string{"code": oldCode, "password": userPassword}), http.StatusOK)
		unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: user.ID}, "is_active = false")

		assertCanActivate(t, user)
		unittest.AssertExistsAndLoadBean(t, &user_model.EmailAddress{UID: user.ID, Email: "corrected@example.com"}, "is_activated = true")
	})

	t.Run("Address changed and account activated by an admin", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := signUp(t, "activated-with-address")
		editAsAdmin(t, user.Name, map[string]any{"email": "activated@example.com", "active": true})

		unittest.AssertExistsAndLoadBean(t, &user_model.EmailAddress{UID: user.ID, Email: "activated@example.com"}, "is_activated = true")
		loginUserWithPassword(t, "activated@example.com", userPassword)
	})

	t.Run("Confirmation of the address removed by an admin", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 10})
		setConfirmed := func(value string) {
			loginUser(t, "user1").MakeRequest(t, NewRequestWithValues(t, "POST", "/admin/emails/activate", map[string]string{
				"uid":      "10",
				"email":    user.Email,
				"primary":  "1",
				"activate": value,
			}), http.StatusSeeOther)
		}

		session := loginUser(t, user.Name)
		code := activationCode(t, user)
		editAsAdmin(t, user.Name, map[string]any{"active": false})
		setConfirmed("0")
		unittest.AssertExistsAndLoadBean(t, &user_model.EmailAddress{UID: user.ID, Email: user.Email}, "is_activated = false")
		assertStaysDeactivated(t, session, user, code)

		setConfirmed("1")
		unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: user.ID}, "is_active = true")
		setConfirmed("0")
		assertCanActivate(t, user)
	})
}
