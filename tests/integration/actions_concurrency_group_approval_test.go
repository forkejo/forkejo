// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"testing"

	actions_model "forgejo.org/models/actions"
	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActionConcurrencyGroupQueueNeedApproval(t *testing.T) {
	defer unittest.OverrideFixtures("tests/integration/fixtures/TestActionConcurrencyGroupQueue")()
	require.NoError(t, unittest.PrepareTestDatabase())
	runner := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRunner{ID: 1004}, "owner_id = 0 AND repo_id = 0")

	defer test.MockVariableValue(&setting.Actions.ConcurrencyGroupQueueEnabled, true)()

	e := db.GetEngine(t.Context())

	affected, err := e.Table(&actions_model.ActionRun{}).Where("id = ?", 500).
		Update(map[string]any{"need_approval": true, "status": actions_model.StatusBlocked})
	require.NoError(t, err)
	require.EqualValues(t, 1, affected)
	affected, err = e.Table(&actions_model.ActionRunJob{}).Where("id = ?", 500).
		Update(map[string]any{"status": actions_model.StatusBlocked})
	require.NoError(t, err)
	require.EqualValues(t, 1, affected)

	jobs, err := actions_model.GetAvailableJobsForRunner(e, runner)
	require.NoError(t, err)

	ids := []int64{}
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	assert.ElementsMatch(t, []int64{501}, ids, "a run that needs approval must not block its concurrency group")
}
