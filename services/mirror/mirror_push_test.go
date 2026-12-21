// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package mirror

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	git_model "forgejo.org/models/git"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/git"
	"forgejo.org/modules/json"
	"forgejo.org/modules/lfs"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/storage"
	"forgejo.org/modules/test"

	"github.com/stretchr/testify/assert"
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

func TestPushMirrorLFSDoesNotUploadUnrequestedObjects(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	lfsStorage, err := storage.NewLocalStorage(t.Context(), &setting.Storage{Path: t.TempDir()})
	require.NoError(t, err)
	defer test.MockVariableValue(&storage.LFS, lfsStorage)()
	defer test.MockVariableValue(&setting.LFSClient.BatchOperationConcurrency, 8)()

	pointer := storeLFSObjectOfRepo(t, 2, "LFS test content of repository 2")
	other := storeLFSObjectOfRepo(t, 1, "LFS test content of repository 1")
	gitRepo := openRepoWithLFSPointerFile(t, pointer)

	// the remote answers the request for the object of repository 2 with the object of repository 1
	var mu sync.Mutex
	var uploaded []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/objects/batch" {
			content, _ := io.ReadAll(r.Body)
			mu.Lock()
			uploaded = append(uploaded, string(content))
			mu.Unlock()
			return
		}
		w.Header().Set("Content-Type", lfs.MediaType)
		_ = json.NewEncoder(w).Encode(&lfs.BatchResponse{
			Objects: []*lfs.ObjectResponse{{Pointer: other, Actions: map[string]*lfs.Link{"upload": {Href: "http://" + r.Host + "/upload"}}}},
		})
	}))
	defer server.Close()
	endpoint, err := url.Parse(server.URL)
	require.NoError(t, err)

	err = pushAllLFSObjects(t.Context(), 2, gitRepo, lfs.NewClient(endpoint, server.Client().Transport))
	mu.Lock()
	defer mu.Unlock()
	assert.Empty(t, uploaded)
	assert.ErrorContains(t, err, "unrequested object in batch response")
}
