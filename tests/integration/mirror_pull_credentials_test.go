// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	migrations_allowlist "forgejo.org/services/migrations/allowlist"
	mirror_service "forgejo.org/services/mirror"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func storePullMirrorAddress(t *testing.T, address string) *repo_model.Mirror {
	t.Helper()

	mirror := unittest.AssertExistsAndLoadBean(t, &repo_model.Mirror{RepoID: 5})
	require.NoError(t, git.NewCommand(t.Context(), "remote", "add", "--mirror=fetch").AddDynamicArguments(mirror.GetRemoteName(), "http://127.0.0.1").
		Run(&git.RunOpts{Dir: mirror.GetRepository(t.Context()).RepoPath()}))
	require.NoError(t, mirror.UpdateRemoteAddress(t.Context(), address))
	return mirror
}

func TestMirrorPullStoredCredentials(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValueWithReset(&setting.Migrations.AllowLocalNetworks, true, func() { require.NoError(t, migrations_allowlist.Init()) })()
	defer test.MockVariableValue(&setting.Migrations.AllowUnencrypted, true)()

	const settingsLink = "/org3/repo5/settings"

	var lock sync.Mutex
	var receivedPasswords []string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, password, ok := r.BasicAuth(); ok {
			lock.Lock()
			receivedPasswords = append(receivedPasswords, password)
			lock.Unlock()
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer remote.Close()

	storedAddress := remote.URL + "/stored/repo.git"
	storePullMirrorAddress(t, strings.Replace(storedAddress, "http://", "http://somebody:stored-password@", 1))

	session := loginUser(t, "user2")
	postSettings := func(t *testing.T, values map[string]string) *url.Userinfo {
		t.Helper()
		form := map[string]string{"action": "mirror", "interval": "8h0m0s", "mirror_username": "somebody"}
		for name, value := range values {
			form[name] = value
		}
		session.MakeRequest(t, NewRequestWithValues(t, "POST", settingsLink, form), http.StatusSeeOther)

		mirror := unittest.AssertExistsAndLoadBean(t, &repo_model.Mirror{RepoID: 5})
		address, err := mirror.DecryptRemoteAddress()
		require.NoError(t, err)
		has, value := address.Get()
		require.True(t, has)
		parsed, err := url.Parse(value)
		require.NoError(t, err)
		return parsed.User
	}
	syncMirror := func(t *testing.T) []string {
		t.Helper()
		lock.Lock()
		receivedPasswords = nil
		lock.Unlock()
		assert.False(t, mirror_service.SyncPullMirror(t.Context(), 5))
		lock.Lock()
		defer lock.Unlock()
		return receivedPasswords
	}

	t.Run("Kept when only the interval changes", func(t *testing.T) {
		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", settingsLink), http.StatusOK).Body)
		user := postSettings(t, map[string]string{"mirror_address": page.GetInputValueByID("mirror_address"), "interval": "24h0m0s"})
		assert.Equal(t, "somebody:stored-password", user.String())
		assert.Contains(t, syncMirror(t), "stored-password")
	})

	t.Run("Dropped when the address changes", func(t *testing.T) {
		user := postSettings(t, map[string]string{"mirror_address": remote.URL + "/somebody-else/repo.git"})
		assert.Equal(t, "somebody:", user.String())
		assert.NotContains(t, syncMirror(t), "stored-password")
	})

	t.Run("Stays dropped when the address changes back", func(t *testing.T) {
		user := postSettings(t, map[string]string{"mirror_address": storedAddress})
		assert.Equal(t, "somebody:", user.String())
	})

	t.Run("Entered with the new address", func(t *testing.T) {
		user := postSettings(t, map[string]string{"mirror_address": remote.URL + "/moved/repo.git", "mirror_password": "new-password"})
		assert.Equal(t, "somebody:new-password", user.String())
		assert.Contains(t, syncMirror(t), "new-password")
	})
}

func TestMirrorPullStoredLFSEndpoint(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValueWithReset(&setting.Migrations.AllowLocalNetworks, true, func() { require.NoError(t, migrations_allowlist.Init()) })()
	defer test.MockVariableValue(&setting.Migrations.AllowUnencrypted, true)()

	const (
		settingsLink   = "/org3/repo5/settings"
		address        = "http://127.0.0.1/stored/repo.git"
		storedEndpoint = "http://somebody:stored-password@127.0.0.1/stored/lfs"
		shownEndpoint  = "http://127.0.0.1/stored/lfs"
	)
	mirror := storePullMirrorAddress(t, address)
	mirror.LFS, mirror.LFSEndpoint = true, storedEndpoint
	require.NoError(t, repo_model.UpdateMirror(t.Context(), mirror))

	session := loginUser(t, "user2")
	postEndpoint := func(t *testing.T, endpoint string) string {
		t.Helper()
		session.MakeRequest(t, NewRequestWithValues(t, "POST", settingsLink, map[string]string{
			"action": "mirror", "interval": "8h0m0s", "mirror_address": address, "mirror_lfs": "on", "mirror_lfs_endpoint": endpoint,
		}), http.StatusSeeOther)
		return unittest.AssertExistsAndLoadBean(t, &repo_model.Mirror{RepoID: 5}).LFSEndpoint
	}

	resp := session.MakeRequest(t, NewRequest(t, "GET", settingsLink), http.StatusOK)
	assert.NotContains(t, resp.Body.String(), "stored-password")
	NewHTMLParser(t, resp.Body).AssertAttrEqual(t, "#mirror_lfs_endpoint", "value", shownEndpoint)

	assert.Equal(t, storedEndpoint, postEndpoint(t, shownEndpoint))
	assert.Equal(t, "http://127.0.0.1/another/lfs", postEndpoint(t, "http://127.0.0.1/another/lfs"))
	assert.Empty(t, postEndpoint(t, ""))
}
