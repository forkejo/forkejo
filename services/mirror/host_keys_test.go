// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package mirror

import (
	"testing"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddPushMirrorRemoteWiki(t *testing.T) {
	defer test.MockVariableValue(&setting.RepoRootPath, t.TempDir())()
	defer test.MockVariableValue(&setting.Git.HomePath, t.TempDir())()

	repo := &repo_model.Repository{OwnerName: "user2", Name: "repo"}
	for _, path := range []string{repo.RepoPath(), repo.WikiPath()} {
		require.NoError(t, git.InitRepository(t.Context(), path, true, git.Sha1ObjectFormat.Name()))
	}

	// Answers for every host and repository
	t.Setenv("GIT_SSH_COMMAND", "git upload-pack '"+repo.WikiPath()+"' #")
	t.Setenv("GIT_SSH_VARIANT", "ssh")

	addRemote := func(t *testing.T, name, hostKeys string) error {
		t.Helper()
		m := &repo_model.PushMirror{Repo: repo, RemoteName: name, HostKeys: hostKeys}
		require.NoError(t, addPushMirrorRemote(t.Context(), m, "ssh://git@example.com/a.git"))
		_, err := git.GetRemoteAddress(t.Context(), repo.WikiPath(), name)
		return err
	}

	t.Run("NotPinned", func(t *testing.T) {
		require.NoError(t, addRemote(t, "not_pinned", ""))
	})
	t.Run("Pinned", func(t *testing.T) {
		assert.Error(t, addRemote(t, "pinned", "* ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAboOZ3uyu7j1esMSHocyJ+BZKh+Z1XeqFoApaemw1Ly\n"))
	})
}
