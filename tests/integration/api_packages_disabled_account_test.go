// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/tests"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackageDisabledAccount(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const packageURL = "/api/packages/privated_org/generic/disabled-account"

	admin := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})
	require.True(t, admin.IsAdmin)
	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})
	require.False(t, user.IsAdmin)

	type login struct {
		name string
		add  func(*RequestWrapper) *RequestWrapper
	}
	registryToken := func(t *testing.T, add func(*RequestWrapper) *RequestWrapper) string {
		resp := MakeRequest(t, add(NewRequest(t, "GET", "/v2/token")), http.StatusOK)
		var response struct {
			Token string `json:"token"`
		}
		DecodeJSON(t, resp, &response)
		require.NotEmpty(t, response.Token)
		return "Bearer " + response.Token
	}
	bearer := func(token string) func(*RequestWrapper) *RequestWrapper {
		return func(req *RequestWrapper) *RequestWrapper { return req.AddTokenAuth(token) }
	}
	loginsOf := func(t *testing.T, account *user_model.User) (password, accessToken, registry login) {
		token := getUserToken(t, account.Name, auth_model.AccessTokenScopeWritePackage)
		password = login{"password", func(req *RequestWrapper) *RequestWrapper { return req.AddBasicAuth(account.Name) }}
		accessToken = login{"access token", func(req *RequestWrapper) *RequestWrapper {
			req.SetBasicAuth(account.Name, token)
			return req
		}}
		registry = login{"registry token", bearer(registryToken(t, accessToken.add))}
		return password, accessToken, registry
	}

	assertOpenRoutes := func(t *testing.T, login login, status int) {
		t.Helper()
		for _, route := range []string{
			"GET /v2",
			"GET /v2/token",
			"GET /v2/_catalog",
			"GET /api/packages/privated_org/nuget/index.json",
			"POST /api/packages/privated_org/swift/login",
		} {
			method, url, _ := strings.Cut(route, " ")
			resp := MakeRequest(t, login.add(NewRequest(t, method, url)), NoExpectedStatus)
			assert.Equal(t, status, resp.Code, "%s with %s", route, login.name)
			if status == http.StatusUnauthorized && strings.HasPrefix(url, "/v2") {
				assert.Equal(t, []string{`Bearer realm="` + setting.AppURL + `v2/token",service="container_registry",scope="*"`}, resp.Header().Values("WWW-Authenticate"))
			}
		}
	}
	version := 0
	assertPackage := func(t *testing.T, login login, downloadStatus, uploadStatus int) {
		t.Helper()
		version++
		resp := MakeRequest(t, login.add(NewRequest(t, "GET", packageURL+"/1.0.0/file.bin")), NoExpectedStatus)
		assert.Equal(t, downloadStatus, resp.Code, "download with %s", login.name)
		resp = MakeRequest(t, login.add(NewRequestWithBody(t, "PUT", fmt.Sprintf("%s/2.0.%d/file.bin", packageURL, version), strings.NewReader("content"))), NoExpectedStatus)
		assert.Equal(t, uploadStatus, resp.Code, "upload with %s", login.name)
	}

	adminPassword, adminToken, adminRegistry := loginsOf(t, admin)
	userPassword, userToken, userRegistry := loginsOf(t, user)
	MakeRequest(t, adminToken.add(NewRequestWithBody(t, "PUT", packageURL+"/1.0.0/file.bin", strings.NewReader("content"))), http.StatusCreated)

	assertAllowed := func(t *testing.T, logins ...login) {
		t.Helper()
		for _, login := range logins {
			assertOpenRoutes(t, login, http.StatusOK)
		}
	}
	setColumn := func(t *testing.T, account *user_model.User, column string, change func(*user_model.User)) {
		original := *account
		changed := original
		change(&changed)
		require.NoError(t, user_model.UpdateUserCols(t.Context(), &changed, column))
		t.Cleanup(func() { require.NoError(t, user_model.UpdateUserCols(db.DefaultContext, &original, column)) })
	}
	assertAdminRefused := func(t *testing.T, logins ...login) {
		t.Helper()
		for _, login := range logins {
			assertPackage(t, login, http.StatusUnauthorized, http.StatusUnauthorized)
			assertOpenRoutes(t, login, http.StatusUnauthorized)
		}
	}

	t.Run("Allowed", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		assertAllowed(t, adminPassword, adminToken, adminRegistry, userPassword, userToken, userRegistry)
		assertPackage(t, adminToken, http.StatusOK, http.StatusCreated)
	})

	t.Run("DeactivatedAdmin", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		setColumn(t, admin, "is_active", func(u *user_model.User) { u.IsActive = false })
		assertAdminRefused(t, adminPassword, adminToken, adminRegistry)
	})

	t.Run("ProhibitedAdmin", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		setColumn(t, admin, "prohibit_login", func(u *user_model.User) { u.ProhibitLogin = true })
		assertAdminRefused(t, adminToken, adminRegistry)
	})

	t.Run("DeactivatedUser", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		setColumn(t, user, "is_active", func(u *user_model.User) { u.IsActive = false })
		for _, login := range []login{userPassword, userToken, userRegistry} {
			assertOpenRoutes(t, login, http.StatusUnauthorized)
		}
	})

	t.Run("AllowedAgain", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		assertAllowed(t, adminPassword, adminToken, adminRegistry, userPassword, userToken, userRegistry)
		assertPackage(t, adminToken, http.StatusOK, http.StatusCreated)
	})

	t.Run("UserWithoutRequiredTwoFactor", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.GlobalTwoFactorRequirement, setting.AllTwoFactorRequirement)()
		for _, login := range []login{userPassword, userToken, userRegistry} {
			assertOpenRoutes(t, login, http.StatusUnauthorized)
		}

		anonymous := login{"anonymous token", bearer(registryToken(t, func(req *RequestWrapper) *RequestWrapper { return req }))}
		task := login{"task token", bearer(registryToken(t, func(req *RequestWrapper) *RequestWrapper {
			req.SetBasicAuth("user", "8061e833a55f6fc0157c98b883e91fcfeeb1a71a")
			return req
		}))}
		for _, login := range []login{anonymous, task} {
			for _, url := range []string{"/v2", "/v2/_catalog"} {
				resp := MakeRequest(t, login.add(NewRequest(t, "GET", url)), NoExpectedStatus)
				assert.Equal(t, http.StatusOK, resp.Code, "%s with %s", url, login.name)
			}
		}
	})

	t.Run("AdminWithoutRequiredTwoFactor", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.GlobalTwoFactorRequirement, setting.AdminTwoFactorRequirement)()
		assertAdminRefused(t, adminPassword, adminToken, adminRegistry)
		assertAllowed(t, userToken)

		key, err := totp.Generate(totp.GenerateOpts{SecretSize: 40, Issuer: "forgejo-test", AccountName: admin.Name})
		require.NoError(t, err)
		require.NoError(t, auth_model.NewTwoFactor(t.Context(), &auth_model.TwoFactor{UID: admin.ID}, key.Secret()))
		assertAllowed(t, adminToken, adminRegistry)
		assertPackage(t, adminToken, http.StatusOK, http.StatusCreated)
	})
}
