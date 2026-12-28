// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forgejo.org/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckIfDiffDiffersPush(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, InitRepository(t.Context(), tmpDir, false, Sha1ObjectFormat.Name()))

	gitRepo, err := openRepositoryWithDefaultContext(tmpDir)
	require.NoError(t, err)
	defer gitRepo.Close()

	run := func(t *testing.T, args ...string) {
		t.Helper()
		_, _, err := NewCommand(t.Context()).AddArguments(ToTrustedCmdArgs(args)...).RunStdString(&RunOpts{Dir: tmpDir})
		require.NoError(t, err)
	}
	commit := func(t *testing.T, files map[string]string) {
		t.Helper()
		for name, content := range files {
			if content == "" {
				require.NoError(t, os.Remove(filepath.Join(tmpDir, name)))
			} else {
				require.NoError(t, os.WriteFile(filepath.Join(tmpDir, name), []byte(content), 0o600))
			}
		}
		run(t, "add", "--all")
		run(t, "commit", "--allow-empty", "-m", "commit")
	}

	lines := func(first, last string) string {
		return first + "\n" + strings.Repeat("line\n", 50) + last + "\n"
	}
	guard := lines("guard", "end")
	fixedGuard := lines("guard", "fixed")
	app := lines("first", "last")

	run(t, "switch", "-c", "fork-point")
	commit(t, map[string]string{"guard": guard, "app": app})

	// The approved change adds and modifies a file.
	run(t, "switch", "-c", "approved", "fork-point")
	commit(t, map[string]string{"feature": "feature\n", "app": lines("first", "approved")})

	// Afterwards, the base branch fixes another file.
	run(t, "switch", "-c", "base", "fork-point")
	commit(t, map[string]string{"guard": fixedGuard})

	check := func(t *testing.T, base, oldCommit string, expected bool) {
		t.Helper()
		changed, err := gitRepo.CheckIfDiffDiffers(base, oldCommit, "HEAD", nil)
		require.NoError(t, err)
		assert.Equal(t, expected, changed)
	}

	t.Run("Drop a file of the approved change", func(t *testing.T) {
		run(t, "switch", "-c", "dropped", "approved")
		commit(t, map[string]string{"feature": ""})
		check(t, "base", "approved", true)
	})

	t.Run("Amended message", func(t *testing.T) {
		run(t, "switch", "-c", "amended", "approved")
		run(t, "commit", "--amend", "-m", "reworded")
		check(t, "base", "approved", false)
	})

	t.Run("Merge of the base branch", func(t *testing.T) {
		run(t, "switch", "-c", "merged", "approved")
		run(t, "merge", "--no-ff", "base")
		check(t, "base", "approved", false)
	})

	t.Run("Rebase", func(t *testing.T) {
		run(t, "switch", "-c", "rebased", "approved")
		run(t, "rebase", "base")
		check(t, "base", "approved", false)
	})

	t.Run("Squashed rebase", func(t *testing.T) {
		run(t, "switch", "-c", "squashed", "base")
		run(t, "merge", "--squash", "approved")
		commit(t, nil)
		check(t, "base", "approved", false)
	})

	t.Run("Merge of a base branch that changed the same file", func(t *testing.T) {
		run(t, "switch", "-c", "same-file-base", "base")
		commit(t, map[string]string{"app": lines("base", "last")})
		run(t, "switch", "-c", "same-file", "approved")
		run(t, "merge", "--no-ff", "same-file-base")
		check(t, "same-file-base", "approved", false)

		commit(t, map[string]string{"app": lines("first", "approved")})
		check(t, "same-file-base", "approved", true)
	})

	t.Run("Base branch absorbed a part of the approved change", func(t *testing.T) {
		run(t, "switch", "-c", "absorbed-base", "base")
		commit(t, map[string]string{"feature": "feature\n"})
		run(t, "switch", "-c", "absorbed", "approved")
		run(t, "merge", "--no-ff", "absorbed-base")
		check(t, "absorbed-base", "approved", false)
	})

	t.Run("Merge of the base branch that reverts its changes", func(t *testing.T) {
		run(t, "switch", "-c", "reverted", "approved")
		run(t, "merge", "--no-ff", "base")
		commit(t, map[string]string{"guard": guard})
		check(t, "base", "approved", true)
	})

	t.Run("Merge of the base branch that ignores its changes", func(t *testing.T) {
		run(t, "switch", "-c", "ignored", "approved")
		run(t, "merge", "--no-ff", "-s", "ours", "base")
		check(t, "base", "approved", true)
	})

	t.Run("Rebase that drops the approved change", func(t *testing.T) {
		run(t, "switch", "-c", "emptied", "base")
		check(t, "base", "approved", true)
	})

	t.Run("Merge of the base branch with a resolved conflict", func(t *testing.T) {
		run(t, "switch", "-c", "conflict", "fork-point")
		commit(t, map[string]string{"guard": lines("guard", "conflict")})
		run(t, "switch", "-c", "conflict-resolved")
		run(t, "merge", "--no-ff", "-X", "ours", "base")
		check(t, "base", "conflict", true)
	})

	t.Run("Merge base moved back", func(t *testing.T) {
		run(t, "switch", "-c", "approved-late", "base")
		commit(t, map[string]string{"feature": "feature\n"})

		run(t, "switch", "-c", "moved-back", "fork-point")
		commit(t, map[string]string{"feature": "feature\n"})
		check(t, "base", "approved-late", false)

		// The same content as the approved head now includes the changes of the base branch.
		run(t, "switch", "-c", "moved-back-squashed", "fork-point")
		run(t, "merge", "--squash", "approved-late")
		commit(t, nil)
		check(t, "base", "approved-late", true)
	})

	t.Run("Multiple merge bases", func(t *testing.T) {
		run(t, "switch", "-c", "left", "fork-point")
		commit(t, map[string]string{"left": "left\n"})
		run(t, "switch", "-c", "right", "fork-point")
		commit(t, map[string]string{"guard": fixedGuard})
		run(t, "switch", "-c", "merged-base", "left")
		run(t, "merge", "--no-ff", "right")

		// Compared to left only, the revert of the change of right is not visible.
		run(t, "switch", "-c", "criss-cross", "left")
		run(t, "merge", "--no-ff", "-s", "ours", "right")
		run(t, "merge", "--no-ff", "approved")
		check(t, "merged-base", "approved", true)

		// Merging the base branch without further changes.
		run(t, "switch", "-c", "criss-cross-merged")
		run(t, "commit", "--allow-empty", "-m", "commit")
		check(t, "merged-base", "criss-cross", false)
	})

	t.Run("Unrelated history", func(t *testing.T) {
		run(t, "switch", "--orphan", "unrelated")
		commit(t, map[string]string{"guard": fixedGuard, "app": app})
		commit(t, map[string]string{"guard": "other\n"})
		check(t, "base", "approved", true)
	})

	t.Run("Changed submodule with ignore = all", func(t *testing.T) {
		setSubmodule := func(commitID string) {
			run(t, "update-index", "--add", "--cacheinfo", "160000,"+commitID+",submodule")
			run(t, "commit", "-m", "commit")
		}

		run(t, "switch", "-c", "submodule", "fork-point")
		commit(t, map[string]string{".gitmodules": "[submodule \"submodule\"]\n\tpath = submodule\n\turl = ./submodule\n\tignore = all\n"})
		setSubmodule(strings.Repeat("1", 40))
		run(t, "switch", "-c", "submodule-changed")
		setSubmodule(strings.Repeat("2", 40))
		check(t, "base", "submodule", true)
	})

	t.Run("Unknown commit", func(t *testing.T) {
		_, err := gitRepo.CheckIfDiffDiffers("base", Sha1ObjectFormat.EmptyObjectID().String(), "approved", nil)
		require.Error(t, err)
	})

	t.Run("Without support for git-merge-tree", func(t *testing.T) {
		defer test.MockVariableValue(&SupportGitMergeTree, false)()

		run(t, "switch", "-c", "no-merge-tree", "fork-point")
		commit(t, map[string]string{"feature": "feature\n"})

		run(t, "switch", "-c", "no-merge-tree-merged")
		run(t, "merge", "--no-ff", "base")
		check(t, "base", "no-merge-tree", false)

		commit(t, map[string]string{"guard": guard})
		check(t, "base", "no-merge-tree", true)
	})
}
