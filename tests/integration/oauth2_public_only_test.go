// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"strings"
	"testing"

	auth_model "forgejo.org/models/auth"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/storage"
	"forgejo.org/tests"

	"github.com/stretchr/testify/require"
)

func TestOAuth2PublicOnlyDownloads(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	publicPaths := map[string]string{
		"raw file":           "/user2/repo1/raw/branch/master/README.md",
		"archive":            "/user2/repo1/archive/master.zip",
		"release download":   "/user2/repo1/releases/download/v1.1/attach1",
		"release attachment": "/attachments/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a19",
		"issue attachment":   "/attachments/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
	}
	privatePaths := map[string]string{
		"raw file":           "/user2/repo2/raw/branch/master/test.xml",
		"archive":            "/user2/repo2/archive/master.zip",
		"release download":   "/user2/repo2/releases/download/v1.1/README.md",
		"release attachment": "/attachments/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
		"issue attachment":   "/attachments/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a12",
	}
	for _, paths := range []map[string]string{publicPaths, privatePaths} {
		for _, path := range paths {
			if uuid, isAttachment := strings.CutPrefix(path, "/attachments/"); isAttachment {
				_, err := storage.Attachments.Save(repo_model.AttachmentRelativePath(uuid), strings.NewReader("hello world"), -1)
				require.NoError(t, err)
			}
		}
	}

	testDownloads := func(t *testing.T, paths map[string]string, token string, expectedStatus int) {
		t.Helper()
		for name, path := range paths {
			t.Run(name, func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()
				MakeRequest(t, NewRequest(t, "GET", path).AddTokenAuth(token), expectedStatus)
			})
		}
	}

	session := loginUser(t, "user2")
	scopes := []auth_model.AccessTokenScope{auth_model.AccessTokenScopeReadRepository, auth_model.AccessTokenScopeReadIssue}

	unlimitedToken := createOAuth2Token(t, session, scopes)
	t.Run("Unlimited token, public repository", func(t *testing.T) {
		testDownloads(t, publicPaths, unlimitedToken, http.StatusOK)
	})
	t.Run("Unlimited token, private repository", func(t *testing.T) {
		testDownloads(t, privatePaths, unlimitedToken, http.StatusOK)
	})

	unittest.AssertSuccessfulDelete(t, &auth_model.OAuth2Grant{UserID: 2, ApplicationID: 2})

	publicOnlyToken := createOAuth2Token(t, session, append(scopes, auth_model.AccessTokenScopePublicOnly))
	t.Run("Public-only token, public repository", func(t *testing.T) {
		testDownloads(t, publicPaths, publicOnlyToken, http.StatusOK)
	})
	t.Run("Public-only token, private repository", func(t *testing.T) {
		testDownloads(t, privatePaths, publicOnlyToken, http.StatusNotFound)
	})
}
