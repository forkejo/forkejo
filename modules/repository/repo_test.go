// Copyright 2024 The Gitea Authors. All rights reserved.
// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"path"
	"strings"
	"testing"

	git_model "forgejo.org/models/git"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/git"
	"forgejo.org/modules/lfs"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/storage"
	"forgejo.org/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_calcSync(t *testing.T) {
	gitTags := []*git.Tag{
		/*{
			Name: "v0.1.0-beta", //deleted tag
			Object: git.MustIDFromString(""),
		},
		{
			Name: "v0.1.1-beta", //deleted tag but release should not be deleted because it's a release
			Object: git.MustIDFromString(""),
		},
		*/
		{
			Name:   "v1.0.0", // keep as before
			Object: git.MustIDFromString("1006e6e13c73ad3d9e2d5682ad266b5016523485"),
		},
		{
			Name:   "v1.1.0", // retagged with new commit id
			Object: git.MustIDFromString("bbdb7df30248e7d4a26a909c8d2598a152e13868"),
		},
		{
			Name:   "v1.2.0", // new tag
			Object: git.MustIDFromString("a5147145e2f24d89fd6d2a87826384cc1d253267"),
		},
	}

	dbReleases := []*shortRelease{
		{
			ID:      1,
			TagName: "v0.1.0-beta",
			Sha1:    "244758d7da8dd1d9e0727e8cb7704ed4ba9a17c3",
			IsTag:   true,
		},
		{
			ID:      2,
			TagName: "v0.1.1-beta",
			Sha1:    "244758d7da8dd1d9e0727e8cb7704ed4ba9a17c3",
			IsTag:   false,
		},
		{
			ID:      3,
			TagName: "v1.0.0",
			Sha1:    "1006e6e13c73ad3d9e2d5682ad266b5016523485",
		},
		{
			ID:      4,
			TagName: "v1.1.0",
			Sha1:    "53ab18dcecf4152b58328d1f47429510eb414d50",
		},
	}

	inserts, deletes, updates := calcSync(gitTags, dbReleases)
	if assert.Len(t, inserts, 1, "inserts") {
		assert.Equal(t, *gitTags[2], *inserts[0], "inserts equal")
	}

	if assert.Len(t, deletes, 1, "deletes") {
		assert.EqualValues(t, 1, deletes[0], "deletes equal")
	}

	if assert.Len(t, updates, 1, "updates") {
		assert.Equal(t, *gitTags[1], *updates[0], "updates equal")
	}
}

func TestSyncReleasesWithTags(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	// Can be any repository that doesn't have the git tag releases.
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})

	t.Run("SHA1", func(t *testing.T) {
		tmpDir := t.TempDir()

		require.NoError(t, git.InitRepository(t.Context(), tmpDir, false, git.Sha1ObjectFormat.Name()))
		gitRepo, err := git.OpenRepository(t.Context(), tmpDir)
		require.NoError(t, err)
		defer gitRepo.Close()

		require.NoError(t, os.WriteFile(path.Join(tmpDir, "README.md"), []byte("testing the testing"), 0o666))
		require.NoError(t, git.AddChanges(tmpDir, true))
		require.NoError(t, git.CommitChanges(tmpDir, git.CommitChangesOptions{Message: "Add README"}))
		require.NoError(t, gitRepo.CreateAnnotatedTag("v1.0.0", "First release \\o/", "HEAD"))

		require.NoError(t, SyncReleasesWithTags(t.Context(), repo, gitRepo))

		release := unittest.AssertExistsAndLoadBean(t, &repo_model.Release{RepoID: repo.ID, TagName: "v1.0.0"})
		assert.Equal(t, "First release \\o/\n", release.Note)
		assert.True(t, release.IsTag)
		assert.EqualValues(t, 1, release.NumCommits)
	})

	t.Run("SHA256", func(t *testing.T) {
		if !git.SupportHashSha256 {
			t.Skip("skipping because installed Git version doesn't support SHA256")
		}

		tmpDir := t.TempDir()

		require.NoError(t, git.InitRepository(t.Context(), tmpDir, false, git.Sha256ObjectFormat.Name()))
		gitRepo, err := git.OpenRepository(t.Context(), tmpDir)
		require.NoError(t, err)
		defer gitRepo.Close()

		require.NoError(t, os.WriteFile(path.Join(tmpDir, "README.md"), []byte("testing the testing"), 0o666))
		require.NoError(t, git.AddChanges(tmpDir, true))
		require.NoError(t, git.CommitChanges(tmpDir, git.CommitChangesOptions{Message: "Add README"}))
		require.NoError(t, gitRepo.CreateAnnotatedTag("v2.0.0", "Second release \\o/", "HEAD"))

		require.NoError(t, SyncReleasesWithTags(t.Context(), repo, gitRepo))

		release := unittest.AssertExistsAndLoadBean(t, &repo_model.Release{RepoID: repo.ID, TagName: "v2.0.0"})
		assert.Equal(t, "Second release \\o/\n", release.Note)
		assert.True(t, release.IsTag)
		assert.EqualValues(t, 1, release.NumCommits)
	})
}

func TestStoreMissingLfsObjectsRequiresContent(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	lfsStorage, err := storage.NewLocalStorage(t.Context(), &setting.Storage{Path: t.TempDir()})
	require.NoError(t, err)
	defer test.MockVariableValue(&storage.LFS, lfsStorage)()

	// the content store has an object that only repository 1 is linked to, repository 2 has a pointer file for it
	const content = "LFS test content"
	sum := sha256.Sum256([]byte(content))
	pointer := lfs.Pointer{Oid: hex.EncodeToString(sum[:]), Size: int64(len(content))}
	require.NoError(t, lfs.NewContentStore().Put(pointer, strings.NewReader(content)))
	_, err = git_model.NewLFSMetaObject(t.Context(), 1, pointer)
	require.NoError(t, err)

	tmpDir := t.TempDir()
	require.NoError(t, git.InitRepository(t.Context(), tmpDir, false, git.Sha1ObjectFormat.Name()))
	require.NoError(t, os.WriteFile(path.Join(tmpDir, "file.bin"), []byte(pointer.StringContent()), 0o666))
	require.NoError(t, git.AddChanges(tmpDir, true))
	require.NoError(t, git.CommitChanges(tmpDir, git.CommitChangesOptions{Message: "Add file"}))
	gitRepo, err := git.OpenRepository(t.Context(), tmpDir)
	require.NoError(t, err)
	defer gitRepo.Close()

	remote := lfs.NewClient(&url.URL{Scheme: "file", Path: t.TempDir()}, nil)
	upload := func(content string) {
		require.NoError(t, remote.Upload(t.Context(), []lfs.Pointer{pointer}, func(lfs.Pointer, error) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(content)), nil
		}))
	}
	repo2 := &repo_model.Repository{ID: 2}

	t.Run("remote with other content", func(t *testing.T) {
		upload("bad test content")
		require.ErrorIs(t, StoreMissingLfsObjectsInRepository(t.Context(), repo2, gitRepo, remote), lfs.ErrHashMismatch)

		_, err := git_model.GetLFSMetaObjectByOid(t.Context(), repo2.ID, pointer.Oid)
		require.ErrorIs(t, err, git_model.ErrLFSObjectNotExist)

		object, err := lfs.NewContentStore().Get(pointer)
		require.NoError(t, err)
		defer object.Close()
		stored, err := io.ReadAll(object)
		require.NoError(t, err)
		assert.Equal(t, content, string(stored))
	})

	t.Run("remote with the content", func(t *testing.T) {
		upload(content)
		require.NoError(t, StoreMissingLfsObjectsInRepository(t.Context(), repo2, gitRepo, remote))

		_, err := git_model.GetLFSMetaObjectByOid(t.Context(), repo2.ID, pointer.Oid)
		require.NoError(t, err)
	})
}
