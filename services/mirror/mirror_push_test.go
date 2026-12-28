// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package mirror

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	git_model "forgejo.org/models/git"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/git"
	"forgejo.org/modules/lfs"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/storage"
	"forgejo.org/modules/test"

	"github.com/stretchr/testify/require"
)

func storeLFSObjectOfRepo(t *testing.T, repoID int64, content string) lfs.Pointer {
	t.Helper()
	sum := sha256.Sum256([]byte(content))
	pointer := lfs.Pointer{Oid: hex.EncodeToString(sum[:]), Size: int64(len(content))}
	require.NoError(t, lfs.NewContentStore().Put(pointer, strings.NewReader(content)))
	_, err := git_model.NewLFSMetaObject(t.Context(), repoID, pointer)
	require.NoError(t, err)
	return pointer
}

func openRepoWithLFSPointerFile(t *testing.T, pointer lfs.Pointer) *git.Repository {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, git.InitRepository(t.Context(), dir, false, git.Sha1ObjectFormat.Name()))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.bin"), []byte(pointer.StringContent()), 0o644))
	require.NoError(t, git.AddChanges(dir, true))
	signature := &git.Signature{Name: "Forgejo", Email: "forgejo@example.com", When: time.Now()}
	require.NoError(t, git.CommitChanges(dir, git.CommitChangesOptions{Committer: signature, Author: signature, Message: "Add file"}))
	gitRepo, err := git.OpenRepository(t.Context(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { gitRepo.Close() })
	return gitRepo
}

func TestPushMirrorLFSOnlyPushesObjectsOfTheRepository(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	lfsStorage, err := storage.NewLocalStorage(t.Context(), &setting.Storage{Path: t.TempDir()})
	require.NoError(t, err)
	defer test.MockVariableValue(&storage.LFS, lfsStorage)()

	// the content store has an object that only repository 1 is linked to, repository 2 has a pointer file for it
	pointer := storeLFSObjectOfRepo(t, 1, "LFS test content")
	gitRepo := openRepoWithLFSPointerFile(t, pointer)

	remote := lfs.NewClient(&url.URL{Scheme: "file", Path: t.TempDir()}, nil)
	download := func() error {
		return remote.Download(t.Context(), []lfs.Pointer{pointer}, func(lfs.Pointer, io.ReadCloser, error) error { return nil })
	}

	require.NoError(t, pushAllLFSObjects(t.Context(), 2, gitRepo, remote))
	require.Error(t, download())

	require.NoError(t, pushAllLFSObjects(t.Context(), 1, gitRepo, remote))
	require.NoError(t, download())
}
