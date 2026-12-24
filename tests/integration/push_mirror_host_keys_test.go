// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	"forgejo.org/modules/util"
	migrations_allowlist "forgejo.org/services/migrations/allowlist"
	mirror_service "forgejo.org/services/mirror"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPushMirrorHostKeys(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("SSH executable not present")
	}

	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		defer test.MockVariableValue(&setting.Migrations.AllowLocalNetworks, true)()
		defer test.MockVariableValue(&setting.Mirror.Enabled, true)()
		require.NoError(t, migrations_allowlist.Init())

		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		source := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 2})
		session := loginUser(t, user.Name)
		token := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteRepository)

		host := net.JoinHostPort(setting.SSH.ListenHost, strconv.Itoa(setting.SSH.ListenPort))
		knownHost := fmt.Sprintf("[%s]:%d", setting.SSH.ListenHost, setting.SSH.ListenPort)
		content, err := os.ReadFile(setting.SSH.ServerHostKeys[0] + ".pub")
		require.NoError(t, err)
		serverKey := strings.TrimSpace(string(content))
		content, _, err = util.GenerateSSHKeypair()
		require.NoError(t, err)
		otherKey := strings.TrimSpace(string(content))

		// Every test starts with its own shared known_hosts file
		sharedKnownHosts := func(t *testing.T, content string) string {
			t.Helper()
			t.Cleanup(test.MockVariableValue(&setting.SSH.RootPath, t.TempDir()))
			path := filepath.Join(setting.SSH.RootPath, "known_hosts")
			if content != "" {
				require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
			}
			return path
		}
		submit := func(t *testing.T, values map[string]string, expectedStatus int) *HTMLDoc {
			t.Helper()
			resp := session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo2/settings", values), expectedStatus)
			return NewHTMLParser(t, resp.Body)
		}
		newTarget := func(t *testing.T) (*repo_model.Repository, string) {
			t.Helper()
			target := forgery.CreateRepository(t, user, &forgery.CreateRepositoryOptions{})
			return target, fmt.Sprintf("ssh://%s/%s.git", host, target.FullName())
		}
		// The stored address doesn't contain the user
		withUser := func(address string) string {
			return strings.Replace(address, "ssh://", "ssh://"+setting.SSH.User+"@", 1)
		}
		allowPush := func(t *testing.T, target *repo_model.Repository, mirror *repo_model.PushMirror) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/"+target.FullName()+"/keys", &api.CreateKeyOption{
				Title: "push mirror", Key: mirror.GetPublicKey(),
			}).AddTokenAuth(token), http.StatusCreated)
		}
		addMirror := func(t *testing.T, hostKeys string) (*repo_model.Repository, *repo_model.PushMirror) {
			t.Helper()
			target, address := newTarget(t)
			submit(t, map[string]string{
				"action": "push-mirror-add", "push_mirror_address": withUser(address), "push_mirror_use_ssh": "true",
				"push_mirror_interval": "0", "push_mirror_host_keys": hostKeys,
			}, http.StatusSeeOther)
			mirror := unittest.AssertExistsAndLoadBean(t, &repo_model.PushMirror{RemoteAddress: address})
			allowPush(t, target, mirror)
			return target, mirror
		}
		listBranches := func(t *testing.T, target *repo_model.Repository) string {
			t.Helper()
			branches, _, err := git.NewCommand(t.Context(), "branch", "--list").RunStdString(&git.RunOpts{Dir: target.RepoPath()})
			require.NoError(t, err)
			return branches
		}
		assertPushed := func(t *testing.T, target *repo_model.Repository, mirror *repo_model.PushMirror) {
			t.Helper()
			assert.True(t, mirror_service.SyncPushMirror(t.Context(), mirror.ID))
			assert.Empty(t, unittest.AssertExistsAndLoadBean(t, &repo_model.PushMirror{ID: mirror.ID}).LastError)
			assert.NotEmpty(t, listBranches(t, target))
		}
		assertRefused := func(t *testing.T, target *repo_model.Repository, mirror *repo_model.PushMirror, message string) {
			t.Helper()
			assert.False(t, mirror_service.SyncPushMirror(t.Context(), mirror.ID))
			assert.Contains(t, unittest.AssertExistsAndLoadBean(t, &repo_model.PushMirror{ID: mirror.ID}).LastError, message)
			assert.Empty(t, listBranches(t, target))
		}
		const refused = "Host key verification failed"

		t.Run("PinnedKey", func(t *testing.T) {
			path := sharedKnownHosts(t, "")
			target, mirror := addMirror(t, serverKey)
			assertPushed(t, target, mirror)
			assert.NoFileExists(t, path)
		})

		t.Run("OtherKeyPinned", func(t *testing.T) {
			sharedKnownHosts(t, knownHost+" "+serverKey+"\n")
			target, mirror := addMirror(t, otherKey)
			assertRefused(t, target, mirror, refused)
		})

		t.Run("OtherKeyShared", func(t *testing.T) {
			sharedKnownHosts(t, knownHost+" "+otherKey+"\n")
			target, mirror := addMirror(t, "")
			assertRefused(t, target, mirror, refused)
			target, mirror = addMirror(t, knownHost+" "+serverKey)
			assertPushed(t, target, mirror)
		})

		t.Run("CertificateAuthorityPinned", func(t *testing.T) {
			sharedKnownHosts(t, "")
			target, mirror := addMirror(t, "@cert-authority * "+serverKey)
			assertRefused(t, target, mirror, refused)
		})

		t.Run("Wiki", func(t *testing.T) {
			path := sharedKnownHosts(t, "")
			source := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
			require.True(t, source.HasWiki())
			target, address := newTarget(t)
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/push_mirrors", &api.CreatePushMirrorOption{
				RemoteAddress: withUser(address), UseSSH: true, Interval: "0", SSHHostKeys: []string{serverKey},
			}).AddTokenAuth(token), http.StatusOK)
			var created api.PushMirror
			DecodeJSON(t, resp, &created)
			mirror := unittest.AssertExistsAndLoadBean(t, &repo_model.PushMirror{RemoteName: created.RemoteName})
			allowPush(t, target, mirror)

			// The target has no wiki, so another repository plays it
			wikiTarget, wikiAddress := newTarget(t)
			allowPush(t, wikiTarget, mirror)
			_, _, err := git.NewCommand(t.Context(), "remote", "add", "--mirror=push").AddDynamicArguments(mirror.RemoteName, withUser(wikiAddress)).RunStdString(&git.RunOpts{Dir: source.WikiPath()})
			require.NoError(t, err)

			assertPushed(t, target, mirror)
			assert.NotEmpty(t, listBranches(t, wikiTarget))
			assert.NoFileExists(t, path)
		})

		t.Run("Edit", func(t *testing.T) {
			sharedKnownHosts(t, "")
			target, mirror := addMirror(t, otherKey)
			edit := func(t *testing.T, hostKeys string, expectedStatus int) *HTMLDoc {
				t.Helper()
				return submit(t, map[string]string{
					"action": "push-mirror-update", "push_mirror_id": strconv.FormatInt(mirror.ID, 10),
					"push_mirror_interval": "0", "push_mirror_host_keys": hostKeys,
				}, expectedStatus)
			}

			edit(t, "", http.StatusSeeOther)
			assertRefused(t, target, mirror, refused)

			assert.Contains(t, edit(t, "example.org "+serverKey, http.StatusOK).Find(".ui.negative.message").Text(), "The SSH host keys are invalid")
			assertRefused(t, target, mirror, refused)

			// Saving starts a push
			edit(t, serverKey, http.StatusSeeOther)
			assert.Eventually(t, func() bool {
				return listBranches(t, target) != "" && unittest.AssertExistsAndLoadBean(t, &repo_model.PushMirror{ID: mirror.ID}).LastError == ""
			}, 30*time.Second, 100*time.Millisecond)
		})

		t.Run("Unreadable", func(t *testing.T) {
			sharedKnownHosts(t, "")
			target, mirror := addMirror(t, serverKey)
			_, _, err := git.NewCommand(t.Context(), "config", "--replace-all").AddDynamicArguments("forkejo."+mirror.RemoteName+".hostKeys", "").RunStdString(&git.RunOpts{Dir: source.RepoPath()})
			require.NoError(t, err)
			assertRefused(t, target, mirror, "unable to read the pinned host keys")

			doc := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo2/settings"), http.StatusOK).Body)
			assert.NotContains(t, doc.Find(fmt.Sprintf(`tr:has(button[data-modal-push-mirror-edit-id="%d"])`, mirror.ID)).Text(), "Host key not pinned")
			submit(t, map[string]string{"action": "push-mirror-remove", "push_mirror_id": strconv.FormatInt(mirror.ID, 10)}, http.StatusSeeOther)
		})

		t.Run("Remove", func(t *testing.T) {
			sharedKnownHosts(t, "")
			_, mirror := addMirror(t, serverKey)
			submit(t, map[string]string{"action": "push-mirror-remove", "push_mirror_id": strconv.FormatInt(mirror.ID, 10)}, http.StatusSeeOther)
			config, err := os.ReadFile(filepath.Join(source.RepoPath(), "config"))
			require.NoError(t, err)
			assert.NotContains(t, string(config), mirror.RemoteName)
		})

		t.Run("Page", func(t *testing.T) {
			sharedKnownHosts(t, "")
			_, pinned := addMirror(t, serverKey)
			_, unpinned := addMirror(t, "")
			doc := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo2/settings"), http.StatusOK).Body)
			row := func(mirror *repo_model.PushMirror) string {
				return fmt.Sprintf(`tr:has(button[data-modal-push-mirror-edit-id="%d"])`, mirror.ID)
			}
			assert.NotContains(t, doc.Find(row(pinned)).Text(), "Host key not pinned")
			assert.Contains(t, doc.Find(row(unpinned)).Text(), "Host key not pinned")
			button := doc.Find(row(pinned) + " button.show-modal")
			assert.Equal(t, "* "+serverKey, strings.TrimSpace(button.AttrOr("data-modal-push-mirror-edit-current-host-keys", "")))
			assert.Empty(t, button.AttrOr("data-modal-push-mirror-edit-host-keys", "missing"))

			_, address := newTarget(t)
			doc = submit(t, map[string]string{
				"action": "push-mirror-add", "push_mirror_address": withUser(address), "push_mirror_use_ssh": "true",
				"push_mirror_interval": "0", "push_mirror_host_keys": "example.org " + serverKey,
			}, http.StatusOK)
			assert.Contains(t, doc.Find(".ui.negative.message").Text(), "The SSH host keys are invalid")
			assert.Equal(t, "example.org "+serverKey, doc.Find("#push_mirror_host_keys").Text())
			unittest.AssertNotExistsBean(t, &repo_model.PushMirror{RemoteAddress: address})
		})

		t.Run("API", func(t *testing.T) {
			sharedKnownHosts(t, "")
			create := func(t *testing.T, option *api.CreatePushMirrorOption, expectedStatus int) *api.PushMirror {
				t.Helper()
				resp := MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo2/push_mirrors", option).AddTokenAuth(token), expectedStatus)
				mirror := &api.PushMirror{}
				if expectedStatus == http.StatusOK {
					DecodeJSON(t, resp, mirror)
				} else {
					unittest.AssertNotExistsBean(t, &repo_model.PushMirror{RemoteAddress: strings.Replace(option.RemoteAddress, setting.SSH.User+"@", "", 1)})
				}
				return mirror
			}

			target, address := newTarget(t)
			create(t, &api.CreatePushMirrorOption{RemoteAddress: withUser(address), UseSSH: true, Interval: "0", SSHHostKeys: []string{"example.org " + serverKey}}, http.StatusBadRequest)
			create(t, &api.CreatePushMirrorOption{RemoteAddress: withUser(address), Interval: "0", SSHHostKeys: []string{serverKey}}, http.StatusBadRequest)
			create(t, &api.CreatePushMirrorOption{RemoteAddress: withUser(address), UseSSH: true, Interval: "0", SSHHostKeys: []string{""}}, http.StatusBadRequest)

			created := create(t, &api.CreatePushMirrorOption{RemoteAddress: withUser(address), UseSSH: true, Interval: "0", SSHHostKeys: []string{otherKey, serverKey}}, http.StatusOK)
			assert.Equal(t, []string{"* " + otherKey, "* " + serverKey}, created.SSHHostKeys)
			resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/repo2/push_mirrors/"+created.RemoteName).AddTokenAuth(token), http.StatusOK)
			var loaded api.PushMirror
			DecodeJSON(t, resp, &loaded)
			assert.Equal(t, created.SSHHostKeys, loaded.SSHHostKeys)

			mirror := unittest.AssertExistsAndLoadBean(t, &repo_model.PushMirror{RemoteAddress: address})
			allowPush(t, target, mirror)
			assertPushed(t, target, mirror)

			_, address = newTarget(t)
			assert.Empty(t, create(t, &api.CreatePushMirrorOption{RemoteAddress: withUser(address), UseSSH: true, Interval: "0"}, http.StatusOK).SSHHostKeys)
		})
	})
}
