// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestAPISudoRequiresAdminScope(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const (
		all       = auth_model.AccessTokenScopeAll
		readAdmin = auth_model.AccessTokenScopeReadAdmin
		readUser  = auth_model.AccessTokenScopeReadUser
		writeUser = auth_model.AccessTokenScopeWriteUser
	)

	getEmails := func(t *testing.T, token string, expectedStatus int) {
		t.Helper()
		for _, req := range []*RequestWrapper{
			NewRequest(t, "GET", "/api/v1/user/emails?sudo=user2").AddTokenAuth(token),
			NewRequest(t, "GET", "/api/v1/user/emails").AddTokenAuth(token).SetHeader("Sudo", "user2"),
		} {
			resp := MakeRequest(t, req, expectedStatus)
			if expectedStatus == http.StatusOK {
				assert.Contains(t, resp.Body.String(), "user2@example.com")
			} else {
				assert.NotContains(t, resp.Body.String(), "user2@example.com")
			}
		}
	}
	addEmail := func(t *testing.T, token, email string, expectedStatus int) {
		t.Helper()
		MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/user/emails?sudo=user2", &api.CreateEmailOption{
			Emails: []string{email},
		}).AddTokenAuth(token), expectedStatus)
		if expectedStatus == http.StatusCreated {
			unittest.AssertExistsAndLoadBean(t, &user_model.EmailAddress{Email: email, UID: 2})
		} else {
			unittest.AssertNotExistsBean(t, &user_model.EmailAddress{Email: email})
		}
	}

	t.Run("Read", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		getEmails(t, getUserToken(t, "user1", readUser), http.StatusForbidden)
		getEmails(t, getUserToken(t, "user1", readAdmin), http.StatusForbidden)
		getEmails(t, getUserToken(t, "user1", readUser, readAdmin), http.StatusOK)
		getEmails(t, getUserToken(t, "user1", all), http.StatusOK)
	})

	t.Run("Write", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		addEmail(t, getUserToken(t, "user1", writeUser), "sudo-1@example.com", http.StatusForbidden)
		addEmail(t, getUserToken(t, "user1", writeUser, readAdmin), "sudo-2@example.com", http.StatusForbidden)
		addEmail(t, getUserToken(t, "user1", writeUser, auth_model.AccessTokenScopeWriteAdmin), "sudo-3@example.com", http.StatusCreated)
		addEmail(t, getUserToken(t, "user1", all), "sudo-4@example.com", http.StatusCreated)
	})

	t.Run("OAuth2", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		getEmails(t, createOAuth2Token(t, loginUser(t, "user1"), []auth_model.AccessTokenScope{"openid", readUser}), http.StatusForbidden)
	})

	t.Run("Password", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/user/emails?sudo=user2").AddBasicAuth("user1"), http.StatusOK)
		assert.Contains(t, resp.Body.String(), "user2@example.com")
	})

	t.Run("Unknown user", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		MakeRequest(t, NewRequest(t, "GET", "/api/v1/user?sudo=nobody").AddTokenAuth(getUserToken(t, "user1", readUser)), http.StatusForbidden)
		MakeRequest(t, NewRequest(t, "GET", "/api/v1/user?sudo=nobody").AddTokenAuth(getUserToken(t, "user1", readUser, readAdmin)), http.StatusNotFound)
	})

	t.Run("Without sudo", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/user/emails").AddTokenAuth(getUserToken(t, "user1", readUser)), http.StatusOK)
		assert.Contains(t, resp.Body.String(), "user1@example.com")
	})
}
