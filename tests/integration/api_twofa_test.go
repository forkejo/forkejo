// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/cache"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/modules/timeutil"
	"forgejo.org/modules/translation"
	"forgejo.org/tests"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPITwoFactor(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 16})

	req := NewRequest(t, "GET", "/api/v1/user").
		AddBasicAuth(user.Name)
	MakeRequest(t, req, http.StatusOK)

	otpKey, err := totp.Generate(totp.GenerateOpts{
		SecretSize:  40,
		Issuer:      "gitea-test",
		AccountName: user.Name,
	})
	require.NoError(t, err)

	tfa := &auth_model.TwoFactor{
		UID: user.ID,
	}

	require.NoError(t, auth_model.NewTwoFactor(db.DefaultContext, tfa, otpKey.Secret()))

	req = NewRequest(t, "GET", "/api/v1/user").
		AddBasicAuth(user.Name)
	MakeRequest(t, req, http.StatusUnauthorized)

	passcode, err := totp.GenerateCode(otpKey.Secret(), time.Now())
	require.NoError(t, err)

	req = NewRequest(t, "GET", "/api/v1/user").
		AddBasicAuth(user.Name)
	req.Header.Set("X-Gitea-OTP", passcode)
	MakeRequest(t, req, http.StatusOK)

	req = NewRequestf(t, "GET", "/api/v1/user").
		AddBasicAuth(user.Name)
	req.Header.Set("X-Forgejo-OTP", passcode)
	MakeRequest(t, req, http.StatusUnauthorized)

	passcode, err = totp.GenerateCode(otpKey.Secret(), time.Now().Add(30*time.Second))
	require.NoError(t, err)

	req = NewRequestf(t, "GET", "/api/v1/user").
		AddBasicAuth(user.Name)
	req.Header.Set("X-Forgejo-OTP", passcode)
	MakeRequest(t, req, http.StatusOK)
}

type totpTester struct {
	user   *user_model.User
	secret string
}

func newTOTPTester(t *testing.T) *totpTester {
	t.Helper()
	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 16})
	key, err := totp.Generate(totp.GenerateOpts{SecretSize: 40, Issuer: "forgejo-test", AccountName: user.Name})
	require.NoError(t, err)
	require.NoError(t, auth_model.NewTwoFactor(t.Context(), &auth_model.TwoFactor{UID: user.ID}, key.Secret()))
	t.Cleanup(func() {
		_, err := db.GetEngine(db.DefaultContext).Where("uid = ?", user.ID).Delete(new(auth_model.TwoFactor))
		require.NoError(t, err)
		clearTOTPAttempts(t, user)
	})
	return &totpTester{user, key.Secret()}
}

func clearTOTPAttempts(t *testing.T, user *user_model.User) {
	t.Helper()
	for _, use := range []auth_model.TOTPUse{auth_model.TOTPUseSignIn, auth_model.TOTPUseRecovery} {
		require.NoError(t, cache.GetCache().Delete(fmt.Sprintf("twofa_attempts_%s_%d", use, user.ID)))
	}
}

func (tester *totpTester) code(t *testing.T) string {
	t.Helper()
	code, err := totp.GenerateCode(tester.secret, time.Now())
	require.NoError(t, err)
	return code
}

func (tester *totpTester) nextCode(t *testing.T) string {
	t.Helper()
	code, err := totp.GenerateCode(tester.secret, time.Now().Add(30*time.Second))
	require.NoError(t, err)
	return code
}

func (tester *totpTester) web(t *testing.T, passcode string, status int) string {
	t.Helper()
	session := loginUser(t, tester.user.Name)
	return session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/two_factor", map[string]string{"passcode": passcode}), status).Body.String()
}

func (tester *totpTester) api(t *testing.T, passcode string, status int) string {
	t.Helper()
	req := NewRequest(t, "GET", "/api/v1/user").AddBasicAuth(tester.user.Name)
	req.Header.Set("X-Forgejo-OTP", passcode)
	return MakeRequest(t, req, status).Body.String()
}

func (tester *totpTester) recover(t *testing.T, passcode, password string, status int) string {
	t.Helper()
	code, err := tester.user.GenerateEmailAuthorizationCode(t.Context(), auth_model.PasswordReset)
	require.NoError(t, err)
	return MakeRequest(t, NewRequestWithValues(t, "POST", "/user/recover_account", map[string]string{
		"code":     code,
		"passcode": passcode,
		"password": password,
	}), status).Body.String()
}

func TestTOTPSingleUse(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const incorrect = "Your passcode is incorrect."

	t.Run("Web", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		code := tester.code(t)
		tester.web(t, code, http.StatusSeeOther)
		assert.Contains(t, tester.web(t, code, http.StatusOK), incorrect)
		assert.Contains(t, tester.web(t, code+" ", http.StatusOK), incorrect)
		tester.web(t, tester.nextCode(t), http.StatusSeeOther)
	})

	t.Run("WebThenAPI", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		code := tester.code(t)
		tester.web(t, code, http.StatusSeeOther)
		tester.api(t, code, http.StatusUnauthorized)
	})

	t.Run("APIThenWeb", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		code := tester.code(t)
		tester.api(t, code, http.StatusOK)
		assert.Contains(t, tester.web(t, code, http.StatusOK), incorrect)
	})

	t.Run("Recovery", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		code := tester.code(t)
		tester.api(t, code, http.StatusOK)
		assert.Contains(t, tester.recover(t, code+" ", "a new password", http.StatusOK), incorrect)
		assert.True(t, unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: tester.user.ID}).ValidatePassword(t.Context(), userPassword))
	})

	t.Run("Enrollment", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})
		loginUser(t, user.Name).EnrollTOTP(t)
		code := unittest.AssertExistsAndLoadBean(t, &auth_model.TwoFactor{UID: user.ID}).LastUsedPasscode
		require.Len(t, code, 6)
		assert.Contains(t, (&totpTester{user: user}).web(t, code, http.StatusOK), incorrect)
	})
}

func TestAPIWebAuthn(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 32})
	unittest.AssertExistsAndLoadBean(t, &auth_model.WebAuthnCredential{UserID: user.ID})

	req := NewRequest(t, "GET", "/api/v1/user")
	req.SetBasicAuth(user.Name, "notpassword")

	resp := MakeRequest(t, req, http.StatusUnauthorized)

	type userResponse struct {
		Message string `json:"message"`
	}
	var userParsed userResponse

	DecodeJSON(t, resp, &userParsed)

	assert.Contains(t, userParsed.Message, "Basic authorization is not allowed while having security keys enrolled")
}

func TestAPIWithRequiredTwoFactor(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	type userResponse struct {
		Message string `json:"message"`
	}

	locale := translation.NewLocale("en-US")

	adminUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})
	normalUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
	inactiveUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 9})
	restrictedUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 29})
	prohibitLoginUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 37})

	require2FaMessage := locale.TrString("error.must_enable_2fa", fmt.Sprintf("%suser/settings/security", setting.AppURL))
	const prohibitedMessage = "This account is prohibited from signing in, please contact your site administrator."
	const loginNotAllowedMessage = "user is not allowed login"

	runTest := func(t *testing.T, user *user_model.User, useTOTP bool, status int, messagePrefix string) {
		t.Helper()
		defer unittest.AssertSuccessfulDelete(t, &auth_model.TwoFactor{UID: user.ID})

		passcode := func() string {
			if !useTOTP {
				return ""
			}

			otpKey, err := totp.Generate(totp.GenerateOpts{
				SecretSize:  40,
				Issuer:      "forgejo-test",
				AccountName: user.Name,
			})
			require.NoError(t, err)

			require.NoError(t, auth_model.NewTwoFactor(t.Context(), &auth_model.TwoFactor{UID: user.ID}, otpKey.Secret()))

			passcode, err := totp.GenerateCode(otpKey.Secret(), time.Now())
			require.NoError(t, err)
			return passcode
		}()

		req := NewRequest(t, "GET", "/api/v1/user").
			AddBasicAuth(user.Name)

		if useTOTP {
			MakeRequest(t, req, http.StatusUnauthorized)

			req = NewRequestf(t, "GET", "/api/v1/user").
				AddBasicAuth(user.Name)
			req.Header.Set("X-Forgejo-OTP", passcode)
		}

		resp := MakeRequest(t, req, status)

		if messagePrefix != "" {
			var response userResponse
			DecodeJSON(t, resp, &response)

			assert.True(t,
				slices.ContainsFunc(
					strings.Split(response.Message, "\n"),
					func(msg string) bool {
						return strings.HasPrefix(msg, messagePrefix)
					},
				),
				"expected prefix %q, but response message was %q", messagePrefix, response.Message)
		}
	}

	t.Run("NoneTwoFactorRequirement", func(t *testing.T) {
		// this should be the default, so don't have to set the variable

		t.Run("no 2fa", func(t *testing.T) {
			runTest(t, adminUser, false, http.StatusOK, "")
			runTest(t, normalUser, false, http.StatusOK, "")
			runTest(t, inactiveUser, false, http.StatusForbidden, prohibitedMessage)
			runTest(t, restrictedUser, false, http.StatusOK, "")
			runTest(t, prohibitLoginUser, false, http.StatusUnauthorized, loginNotAllowedMessage)
		})

		t.Run("enabled 2fa", func(t *testing.T) {
			runTest(t, adminUser, true, http.StatusOK, "")
			runTest(t, normalUser, true, http.StatusOK, "")
			runTest(t, inactiveUser, true, http.StatusForbidden, prohibitedMessage)
			runTest(t, restrictedUser, true, http.StatusOK, "")
			runTest(t, prohibitLoginUser, true, http.StatusUnauthorized, loginNotAllowedMessage)
		})
	})

	t.Run("AllTwoFactorRequirement", func(t *testing.T) {
		defer test.MockVariableValue(&setting.GlobalTwoFactorRequirement, setting.AllTwoFactorRequirement)()

		t.Run("no 2fa", func(t *testing.T) {
			runTest(t, adminUser, false, http.StatusForbidden, require2FaMessage)
			runTest(t, normalUser, false, http.StatusForbidden, require2FaMessage)
			runTest(t, inactiveUser, false, http.StatusForbidden, prohibitedMessage)
			runTest(t, restrictedUser, false, http.StatusForbidden, require2FaMessage)
			runTest(t, prohibitLoginUser, false, http.StatusUnauthorized, loginNotAllowedMessage)
		})

		t.Run("enabled 2fa", func(t *testing.T) {
			runTest(t, adminUser, true, http.StatusOK, "")
			runTest(t, normalUser, true, http.StatusOK, "")
			runTest(t, inactiveUser, true, http.StatusForbidden, prohibitedMessage)
			runTest(t, restrictedUser, true, http.StatusOK, "")
			runTest(t, prohibitLoginUser, true, http.StatusUnauthorized, loginNotAllowedMessage)
		})
	})

	t.Run("AdminTwoFactorRequirement", func(t *testing.T) {
		defer test.MockVariableValue(&setting.GlobalTwoFactorRequirement, setting.AdminTwoFactorRequirement)()

		t.Run("no 2fa", func(t *testing.T) {
			runTest(t, adminUser, false, http.StatusForbidden, require2FaMessage)
			runTest(t, normalUser, false, http.StatusOK, "")
			runTest(t, inactiveUser, false, http.StatusForbidden, prohibitedMessage)
			runTest(t, restrictedUser, false, http.StatusOK, "")
			runTest(t, prohibitLoginUser, false, http.StatusUnauthorized, loginNotAllowedMessage)
		})

		t.Run("enabled 2fa", func(t *testing.T) {
			runTest(t, adminUser, true, http.StatusOK, "")
			runTest(t, normalUser, true, http.StatusOK, "")
			runTest(t, inactiveUser, true, http.StatusForbidden, prohibitedMessage)
			runTest(t, restrictedUser, true, http.StatusOK, "")
			runTest(t, prohibitLoginUser, true, http.StatusUnauthorized, loginNotAllowedMessage)
		})
	})
}

func TestTOTPAttemptLimit(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const (
		wrong     = "0000000"
		incorrect = "Your passcode is incorrect."
		tooMany   = "Too many incorrect passcodes."
		apiLimit  = "too many failed OTP attempts"
	)

	t.Run("Web", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		session := loginUser(t, tester.user.Name)
		for range 5 {
			resp := session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/two_factor", map[string]string{"passcode": wrong}), http.StatusOK)
			assert.Contains(t, resp.Body.String(), incorrect)
		}
		resp := session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/two_factor", map[string]string{"passcode": tester.code(t)}), http.StatusOK)
		assert.Contains(t, resp.Body.String(), tooMany)
		assert.Contains(t, tester.web(t, tester.code(t), http.StatusOK), tooMany)
		assert.Contains(t, tester.api(t, tester.code(t), http.StatusUnauthorized), apiLimit)
	})

	t.Run("API", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		for range 5 {
			assert.NotContains(t, tester.api(t, wrong, http.StatusUnauthorized), apiLimit)
		}
		assert.Contains(t, tester.api(t, tester.code(t), http.StatusUnauthorized), apiLimit)
		assert.Contains(t, tester.web(t, tester.code(t), http.StatusOK), tooMany)
	})

	t.Run("OldSignIn", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		signIn := func(age time.Duration) *TestSession {
			timeutil.MockSet(time.Now().Add(-age))
			defer timeutil.MockUnset()
			return loginUser(t, tester.user.Name)
		}
		post := func(session *TestSession, passcode string, status int) *httptest.ResponseRecorder {
			return session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/two_factor", map[string]string{"passcode": passcode}), status)
		}

		for range 5 {
			resp := post(signIn(16*time.Minute), wrong, http.StatusSeeOther)
			assert.Equal(t, "/user/login", test.RedirectURL(resp))
		}
		old := signIn(16 * time.Minute)
		assert.Equal(t, "/user/login", test.RedirectURL(post(old, tester.code(t), http.StatusSeeOther)))
		old.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusSeeOther)

		recent := signIn(14 * time.Minute)
		assert.NotEqual(t, "/user/login", test.RedirectURL(post(recent, tester.code(t), http.StatusSeeOther)))
		recent.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusOK)
	})

	t.Run("StillAllowed", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		token := getUserToken(t, "user16", auth_model.AccessTokenScopeReadUser)
		tester := newTOTPTester(t)
		for range 10 {
			assert.NotContains(t, tester.api(t, "", http.StatusUnauthorized), apiLimit)
		}
		for range 5 {
			tester.api(t, wrong, http.StatusUnauthorized)
		}
		assert.Contains(t, tester.api(t, tester.code(t), http.StatusUnauthorized), apiLimit)
		MakeRequest(t, NewRequest(t, "GET", "/api/v1/user").AddTokenAuth(token), http.StatusOK)

		twoFactor := unittest.AssertExistsAndLoadBean(t, &auth_model.TwoFactor{UID: tester.user.ID})
		scratchToken := twoFactor.GenerateScratchToken()
		require.NoError(t, auth_model.UpdateTwoFactorScratchToken(t.Context(), twoFactor))
		session := loginUser(t, tester.user.Name)
		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user/two_factor/scratch", map[string]string{"token": scratchToken}), http.StatusSeeOther)
	})

	t.Run("Recovery", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		tester := newTOTPTester(t)
		for range 5 {
			assert.Contains(t, tester.recover(t, wrong, "a new password", http.StatusOK), incorrect)
		}
		assert.Contains(t, tester.recover(t, tester.code(t), "a new password", http.StatusOK), tooMany)
		tester.api(t, tester.code(t), http.StatusOK)

		clearTOTPAttempts(t, tester.user)
		for range 5 {
			tester.api(t, wrong, http.StatusUnauthorized)
		}
		tester.recover(t, tester.nextCode(t), "a new password", http.StatusSeeOther)
		assert.True(t, unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: tester.user.ID}).ValidatePassword(t.Context(), "a new password"))
	})
}
