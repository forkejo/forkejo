// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/tests"

	"github.com/markbates/goth"
	"github.com/stretchr/testify/require"
)

func TestOAuth2MissingUserID(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	source := addAuthSource(t, authSourcePayloadGitLabCustom("gitlab"))
	require.NoError(t, db.Insert(t.Context(), &user_model.ExternalLoginUser{ExternalID: "1234", UserID: 2, LoginSourceID: source.ID}))
	require.NoError(t, db.Insert(t.Context(), &user_model.ExternalLoginUser{ExternalID: "0", UserID: 4, LoginSourceID: source.ID}))

	for name, userID := range map[string]string{"Empty": "", "Zero": "0"} {
		t.Run(name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			defer mockCompleteUserAuth(func(http.ResponseWriter, *http.Request) (goth.User, error) {
				return goth.User{Provider: source.Name, UserID: userID, NickName: "stranger", Email: "stranger@example.com"}, nil
			})()

			callback := "/user/oauth2/gitlab/callback?code=XYZ&state=XYZ"
			session := emptyTestSession(t)
			session.MakeRequest(t, NewRequest(t, "GET", callback), http.StatusInternalServerError)
			session.MakeRequest(t, NewRequest(t, "GET", "/user/settings"), http.StatusSeeOther)

			loginUser(t, "user5").MakeRequest(t, NewRequest(t, "GET", callback), http.StatusInternalServerError)
			unittest.AssertNotExistsBean(t, &user_model.ExternalLoginUser{UserID: 5}, unittest.OrderBy("external_id"))
		})
	}
}
