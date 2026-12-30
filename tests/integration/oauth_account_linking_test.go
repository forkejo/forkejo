// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/keying"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/tests"

	"github.com/markbates/goth"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOAuth2AutomaticAccountLinking(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.OAuth2Client.EnableAutoRegistration, true)()
	defer test.MockVariableValue(&setting.OAuth2Client.AccountLinking, setting.OAuth2AccountLinkingAuto)()

	source := addAuthSource(t, authSourcePayloadGitLabCustom("gitlab"))

	signIn := func(t *testing.T, name, email string) (*TestSession, string) {
		t.Helper()
		defer mockCompleteUserAuth(func(http.ResponseWriter, *http.Request) (goth.User, error) {
			return goth.User{Provider: source.Name, UserID: t.Name(), NickName: name, Email: email}, nil
		})()
		session := emptyTestSession(t)
		resp := session.MakeRequest(t, NewRequest(t, "GET", "/user/oauth2/gitlab/callback?code=XYZ&state=XYZ"), http.StatusSeeOther)
		return session, test.RedirectURL(resp)
	}

	for _, testCase := range []struct {
		name, nickName, email string
		userExists            bool
	}{
		{"Name of a user", "user2", "stranger@example.com", true},
		{"Name of an organization", "org3", "stranger@example.com", false},
		{"Secondary address", "stranger", "user101@example.com", true},
		{"Address that is not confirmed", "stranger", "user11@example.com", false},
		{"Address of an organization", "org3", "org3@example.com", false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			session, redirect := signIn(t, testCase.nickName, testCase.email)
			assert.Equal(t, "/user/link_account", redirect)
			unittest.AssertNotExistsBean(t, &user_model.ExternalLoginUser{ExternalID: t.Name(), LoginSourceID: source.ID}, unittest.OrderBy("external_id"))
			session.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusSeeOther)

			resp := session.MakeRequest(t, NewRequest(t, "GET", "/user/link_account"), http.StatusOK)
			page := NewHTMLParser(t, resp.Body)
			page.AssertElement(t, `.item.active[data-tab="auth-link-signin-tab"]`, testCase.userExists)
			page.AssertElement(t, `.item.active[data-tab="auth-link-signup-tab"]`, !testCase.userExists)
		})
	}

	t.Run("Confirmed primary address", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		session, redirect := signIn(t, "user2", "User5@Example.com")
		assert.Equal(t, "/", redirect)
		unittest.AssertExistsAndLoadBean(t, &user_model.ExternalLoginUser{ExternalID: t.Name(), LoginSourceID: source.ID, UserID: 5}, unittest.OrderBy("external_id"))
		session.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusOK)
	})
}

func TestOAuth2AutomaticAccountLinkingTwoFactor(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.OAuth2Client.EnableAutoRegistration, true)()
	defer test.MockVariableValue(&setting.OAuth2Client.AccountLinking, setting.OAuth2AccountLinkingAuto)()

	source := addAuthSource(t, authSourcePayloadGitLabCustom("gitlab"))
	for _, name := range []string{"user4", "user5"} {
		loginUser(t, name).EnrollTOTP(t)
	}

	signIn := func(t *testing.T, session *TestSession, externalID, name, email, expectedRedirect string) {
		t.Helper()
		defer mockCompleteUserAuth(func(http.ResponseWriter, *http.Request) (goth.User, error) {
			return goth.User{Provider: source.Name, UserID: externalID, NickName: name, Email: email}, nil
		})()
		resp := session.MakeRequest(t, NewRequest(t, "GET", "/user/oauth2/gitlab/callback?code=XYZ&state=XYZ"), http.StatusSeeOther)
		assert.Equal(t, expectedRedirect, test.RedirectURL(resp))
	}
	enterPasscode := func(t *testing.T, session *TestSession, userID int64) {
		t.Helper()
		twoFactor, err := auth_model.GetTwoFactorByUID(t.Context(), userID)
		require.NoError(t, err)
		secret, err := keying.TOTP.Decrypt(twoFactor.Secret, keying.ColumnAndID("secret", twoFactor.ID))
		require.NoError(t, err)
		passcode, err := totp.GenerateCode(string(secret), time.Now().Add(30*time.Second)) // the code of the enrollment can't be used again
		require.NoError(t, err)
		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/two_factor", map[string]string{"passcode": passcode}), http.StatusSeeOther)
		session.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusOK)
	}

	session := emptyTestSession(t)
	signIn(t, session, "abandoned", "user2", "stranger@example.com", "/user/link_account")
	signIn(t, session, "linked", "user2", "user5@example.com", "/user/two_factor")
	enterPasscode(t, session, 5)
	unittest.AssertExistsAndLoadBean(t, &user_model.ExternalLoginUser{ExternalID: "linked", UserID: 5}, unittest.OrderBy("external_id"))
	unittest.AssertNotExistsBean(t, &user_model.ExternalLoginUser{ExternalID: "abandoned"}, unittest.OrderBy("external_id"))

	// a sign-in with a password after a linking that didn't finish the second factor
	session = emptyTestSession(t)
	signIn(t, session, "unfinished", "user2", "User5@example.com", "/user/two_factor")
	resp := session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/login", map[string]string{"user_name": "user4", "password": userPassword}), http.StatusSeeOther)
	assert.Equal(t, "/user/two_factor", test.RedirectURL(resp))
	enterPasscode(t, session, 4)
	unittest.AssertNotExistsBean(t, &user_model.ExternalLoginUser{ExternalID: "unfinished"}, unittest.OrderBy("external_id"))
}
