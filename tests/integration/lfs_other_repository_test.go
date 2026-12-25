// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	git_model "forgejo.org/models/git"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/json"
	"forgejo.org/modules/lfs"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/tests"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestLFSObjectOfOtherRepository(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.LFS.StartServer, true)()

	basic := func(name, password string) func(*RequestWrapper) {
		return func(req *RequestWrapper) { req.SetBasicAuth(name, password) }
	}
	sshToken := func(req *RequestWrapper) {
		token, err := setting.LFS.SigningKey.JWT(lfs.Claims{
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
			RepoID:           1,
			Op:               "upload",
			UserID:           2,
		})
		require.NoError(t, err)
		req.SetHeader("Authorization", "Bearer "+token)
	}
	batch := func(t *testing.T, p lfs.Pointer, authenticate func(*RequestWrapper)) *lfs.ObjectResponse {
		t.Helper()
		req := NewRequestWithJSON(t, "POST", "/user2/repo1.git/info/lfs/objects/batch", &lfs.BatchRequest{Operation: "upload", Objects: []lfs.Pointer{p}}).
			SetHeader("Accept", lfs.AcceptHeader).SetHeader("Content-Type", lfs.MediaType)
		authenticate(req)
		var response lfs.BatchResponse
		require.NoError(t, json.Unmarshal(MakeRequest(t, req, http.StatusOK).Body.Bytes(), &response))
		require.Len(t, response.Objects, 1)
		return response.Objects[0]
	}
	upload := func(t *testing.T, oid string, size int, content string, authenticate func(*RequestWrapper), expectedStatus int) {
		t.Helper()
		req := NewRequestWithBody(t, "PUT", fmt.Sprintf("/user2/repo1.git/info/lfs/objects/%s/%d", oid, size), strings.NewReader(content))
		authenticate(req)
		MakeRequest(t, req, expectedStatus)
	}

	for i, tt := range []struct {
		name         string
		repoID       int64 // 2 is a private repository of user2, who can only read the issues of 24
		authenticate func(*RequestWrapper)
	}{
		{"Password", 2, basic("user2", userPassword)},
		{"Public-only token", 2, basic("user2", getUserToken(t, "user2", auth_model.AccessTokenScopePublicOnly, auth_model.AccessTokenScopeWriteRepository))},
		{"Token for the repository", 2, basic("user2", createFineGrainedRepoAccessToken(t, "user2", []auth_model.AccessTokenScope{auth_model.AccessTokenScopeWriteRepository}, []int64{1}))},
		{"SSH or deploy key", 2, sshToken},
		{"Issues only", 24, basic("user2", userPassword)},
		{"Site administrator", 24, basic("user1", userPassword)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			content := []byte(fmt.Sprintf("content %d", i))
			oid := storeObjectInRepo(t, tt.repoID, &content)
			link := &git_model.LFSMetaObject{RepositoryID: 1, Pointer: lfs.Pointer{Oid: oid}}
			download := "/user2/repo1.git/info/lfs/objects/" + oid

			response := batch(t, lfs.Pointer{Oid: oid, Size: int64(len(content))}, tt.authenticate)
			assert.Nil(t, response.Error)
			assert.Contains(t, response.Actions, "upload")
			upload(t, oid, len(content), "", tt.authenticate, http.StatusUnprocessableEntity)
			upload(t, oid, len(content)+1, string(content), tt.authenticate, http.StatusUnprocessableEntity)
			unittest.AssertNotExistsBean(t, link)
			MakeRequest(t, NewRequest(t, "GET", download), http.StatusNotFound)

			upload(t, oid, len(content), string(content), tt.authenticate, http.StatusOK)
			unittest.AssertExistsAndLoadBean(t, link)
			assert.Equal(t, string(content), MakeRequest(t, NewRequest(t, "GET", download), http.StatusOK).Body.String())
			assert.Empty(t, batch(t, lfs.Pointer{Oid: oid, Size: int64(len(content))}, tt.authenticate).Actions)
		})
	}

	t.Run("Failed upload during another one", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		content := []byte("concurrent uploads")
		oid := storeObjectInRepo(t, 2, &content)
		authenticate := basic("user2", userPassword)
		req := NewRequestWithBody(t, "PUT", fmt.Sprintf("/user2/repo1.git/info/lfs/objects/%s/%d", oid, len(content)), readerFunc(func([]byte) (int, error) {
			upload(t, oid, len(content), string(content), authenticate, http.StatusOK)
			return 0, io.EOF
		}))
		authenticate(req)
		MakeRequest(t, req, http.StatusUnprocessableEntity)
		unittest.AssertExistsAndLoadBean(t, &git_model.LFSMetaObject{RepositoryID: 1, Pointer: lfs.Pointer{Oid: oid}})
	})

	t.Run("Size limit", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.LFS.MaxFileSize, 2)()
		content := []byte("content of another repository")
		oid := storeObjectInRepo(t, 2, &content)
		for _, oid := range []string{oid, strings.Repeat("0", 64)} {
			response := batch(t, lfs.Pointer{Oid: oid, Size: 6}, basic("user2", userPassword))
			require.NotNil(t, response.Error)
			assert.Equal(t, "Size must be less than or equal to 2", response.Error.Message)
		}
	})

	t.Run("Repository settings", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		session := loginUser(t, "user2")
		associate := func(repoID int64, name string, expectedStatus int) *git_model.LFSMetaObject {
			t.Helper()
			content := []byte(name)
			oid := storeObjectInRepo(t, repoID, &content)
			session.MakeRequest(t, NewRequestWithURLValues(t, "POST", "/user2/repo1/settings/lfs/pointers/associate", url.Values{
				"oid": {fmt.Sprintf("%s %d", oid, len(content))},
			}), expectedStatus)
			return &git_model.LFSMetaObject{RepositoryID: 1, Pointer: lfs.Pointer{Oid: oid}}
		}
		unittest.AssertExistsAndLoadBean(t, associate(2, "readable", http.StatusSeeOther))
		unittest.AssertNotExistsBean(t, associate(24, "not readable", http.StatusInternalServerError))
	})
}
