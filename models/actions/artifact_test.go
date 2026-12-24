// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package actions

import (
	"testing"
	"time"

	"forgejo.org/models/unittest"
	"forgejo.org/modules/timeutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateArtifactExpiry(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	task := unittest.AssertExistsAndLoadBean(t, &ActionTask{ID: 48})

	inOneDay := timeutil.TimeStampNow().Add(timeutil.Day)
	endOf9999 := timeutil.TimeStamp(time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC).Unix())

	for name, testCase := range map[string]struct{ requested, expected timeutil.TimeStamp }{
		"one-day":      {inOneDay, inOneDay},
		"before-1970":  {-1000000 * timeutil.Day, 0},
		"end-of-9999":  {endOf9999, maxArtifactExpiry},
		"after-9999":   {3000000 * timeutil.Day, maxArtifactExpiry},
		"already-past": {1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			for range 2 {
				created, err := CreateArtifact(t.Context(), task, name, name+".zip", testCase.requested)
				require.NoError(t, err)
				assert.Equal(t, testCase.expected, created.ExpiredUnix)

				stored := unittest.AssertExistsAndLoadBean(t, &ActionArtifact{ID: created.ID})
				assert.Equal(t, testCase.expected, stored.ExpiredUnix)

				_, err = stored.ExpiredUnix.AsTimeInLocation(time.FixedZone("UTC+14", 14*60*60)).MarshalJSON()
				require.NoError(t, err)
			}
		})
	}
}
