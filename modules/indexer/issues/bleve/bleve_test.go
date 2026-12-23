// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package bleve

import (
	"testing"

	inner_bleve "forgejo.org/modules/indexer/internal/bleve"
	"forgejo.org/modules/indexer/issues/internal/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBleveIndexer(t *testing.T) {
	dir := t.TempDir()
	indexer := NewIndexer(dir)
	defer indexer.Close()

	tests.TestIndexer(t, indexer)
}

func TestRebuildIndexWithOutdatedVisibility(t *testing.T) {
	dir := t.TempDir()

	// Up to this version, issues of public repositories were public even if the owner was not.
	outdated := inner_bleve.NewIndexer(dir, 7, generateIssueIndexMapping)
	_, err := outdated.Init(t.Context())
	require.NoError(t, err)
	outdated.Close()

	indexer := NewIndexer(dir)
	existed, err := indexer.Init(t.Context())
	require.NoError(t, err)
	defer indexer.Close()
	assert.False(t, existed)
}
