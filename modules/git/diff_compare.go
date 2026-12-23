// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later
package git

import (
	"fmt"
	"slices"
	"strings"
)

// CheckIfDiffDiffers returns if the diff of the newCommitID and
// oldCommitID with the merge base of the base branch has changed.
//
// Informally it checks if the following two diffs are exactly the same in their
// contents, thus ignoring different commit IDs, headers and messages:
// 1. git diff --merge-base baseReference newCommitID
// 2. git diff --merge-base baseReference oldCommitID
//
// The diff has not changed either if newCommitID only brings oldCommitID up to
// date with the base branch, by a rebase or a merge without conflicts. The two
// diffs can differ in that case, as the base branch can have changed the same
// files.
func (repo *Repository) CheckIfDiffDiffers(base, oldCommitID, newCommitID string, env []string) (hasChanged bool, err error) {
	oldMergeBases, err := repo.getAllMergeBases(base, oldCommitID, env)
	if err != nil {
		return false, err
	}
	newMergeBases, err := repo.getAllMergeBases(base, newCommitID, env)
	if err != nil {
		return false, err
	}

	if slices.Equal(oldMergeBases, newMergeBases) {
		oldTree, err := repo.getTreeID(oldCommitID, env)
		if err != nil {
			return false, err
		}
		newTree, err := repo.getTreeID(newCommitID, env)
		if err != nil {
			return false, err
		}
		return oldTree != newTree, nil
	}

	// A diff to only one of several merge bases does not show everything that
	// merging newCommitID changes.
	if len(oldMergeBases) == 0 || len(newMergeBases) != 1 {
		return true, nil
	}

	if len(oldMergeBases) == 1 {
		oldDiff, err := repo.getRawDiff(oldMergeBases[0], oldCommitID, env)
		if err != nil {
			return false, err
		}
		newDiff, err := repo.getRawDiff(newMergeBases[0], newCommitID, env)
		if err != nil {
			return false, err
		}
		if oldDiff == newDiff {
			return false, nil
		}
	}

	return repo.checkIfUpdateDiffers(oldMergeBases, newMergeBases[0], oldCommitID, newCommitID, env)
}

// checkIfUpdateDiffers returns if the content of newCommitID is something else
// than the result of merging oldCommitID into newMergeBase without conflicts.
func (repo *Repository) checkIfUpdateDiffers(oldMergeBases []string, newMergeBase, oldCommitID, newCommitID string, env []string) (bool, error) {
	if !SupportGitMergeTree {
		return true, nil
	}

	// If the merge base did not move forward, then the merge would include
	// changes of the base branch that are not part of the diff of oldCommitID.
	mergeBases, err := repo.getAllMergeBases(newMergeBase, oldCommitID, env)
	if err != nil {
		return false, err
	}
	if !slices.Equal(mergeBases, oldMergeBases) {
		return true, nil
	}

	mergedTree, _, err := NewCommand(repo.Ctx, "merge-tree", "--write-tree", "--no-messages").
		AddDynamicArguments(newMergeBase, oldCommitID).
		RunStdString(&RunOpts{Dir: repo.Path, Env: env})
	if err != nil {
		if IsErrorExitCode(err, 1) {
			return true, nil
		}
		return false, fmt.Errorf("unable to merge %s into %s: %w", oldCommitID, newMergeBase, err)
	}

	newTree, err := repo.getTreeID(newCommitID, env)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(mergedTree) != newTree, nil
}

// getAllMergeBases returns the sorted merge bases of base and head, which are
// none if they do not share any history.
func (repo *Repository) getAllMergeBases(base, head string, env []string) ([]string, error) {
	stdout, stderr, err := NewCommand(repo.Ctx, "merge-base", "--all").
		AddDynamicArguments(base, head).
		RunStdString(&RunOpts{Dir: repo.Path, Env: env})
	if err != nil && (!IsErrorExitCode(err, 1) || stderr != "") {
		return nil, fmt.Errorf("unable to get the merge bases of %s and %s: %w", base, head, err)
	}
	mergeBases := strings.Fields(stdout)
	slices.Sort(mergeBases)
	return mergeBases, nil
}

func (repo *Repository) getTreeID(commitID string, env []string) (string, error) {
	stdout, _, err := NewCommand(repo.Ctx, "rev-parse", "--verify").
		AddDynamicArguments(commitID + "^{tree}").
		RunStdString(&RunOpts{Dir: repo.Path, Env: env})
	if err != nil {
		return "", fmt.Errorf("unable to get the tree of %s: %w", commitID, err)
	}
	return strings.TrimSpace(stdout), nil
}

func (repo *Repository) getRawDiff(base, head string, env []string) (string, error) {
	stdout, _, err := NewCommand(repo.Ctx, "diff-tree", "-r", "-z").
		AddDynamicArguments(base, head).
		RunStdString(&RunOpts{Dir: repo.Path, Env: env})
	if err != nil {
		return "", fmt.Errorf("unable to get the raw diff of %s and %s: %w", base, head, err)
	}
	return stdout, nil
}
