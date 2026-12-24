// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package user

import (
	"testing"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/templates"
	"forgejo.org/modules/test"
	"forgejo.org/services/context"
	"forgejo.org/services/contexttest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaginationIssueType(t *testing.T) {
	ctx, _ := contexttest.MockContext(t, "/", contexttest.MockContextOption{Render: templates.HTMLRenderer()})
	ctx.Data["IssueType"] = "issue"
	pager := notificationSubscriptionPager(ctx, 1, 2)
	setting.AppSubURL = "/SubPath"
	out, err := ctx.RenderToHTML("base/paginate", map[string]any{"Link": setting.AppSubURL, "Page": pager})
	require.NoError(t, err)
	assert.Contains(t, out, `<a class=" item navigation" href="/SubPath/?page=2&issueType=issue">`)
}

func TestNotificationsPageSize(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	defer test.MockVariableValue(&setting.API.MaxResponseItems, 2)()

	for perPage, expected := range map[string]int{
		"1":   1,
		"3":   2,
		"100": 2,
	} {
		t.Run(perPage, func(t *testing.T) {
			ctx, _ := contexttest.MockContext(t, "notifications?perPage="+perPage)
			contexttest.LoadUser(t, ctx, 2)

			Notifications(ctx)
			assert.Len(t, ctx.Data["Notifications"], expected)
			assert.Equal(t, expected, ctx.Data["Page"].(*context.Pagination).Paginater.PagingNum())
		})
	}
}

func TestNotificationSubscriptionsReadable(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	defer test.MockVariableValue(&setting.UI.IssuePagingNum, 50)()

	// user4 can't read the private user2/repo2 anymore
	require.NoError(t, db.Insert(t.Context(), &issues_model.IssueWatch{UserID: 4, IssueID: 4, IsWatching: true}))
	require.NoError(t, db.Insert(t.Context(), &issues_model.IssueWatch{UserID: 4, IssueID: 1, IsWatching: true}))
	assert.True(t, unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 2}).IsPrivate)

	ctx, _ := contexttest.MockContext(t, "notifications/subscriptions")
	contexttest.LoadUser(t, ctx, 4)
	NotificationSubscriptions(ctx)

	issues := ctx.Data["Issues"].(issues_model.IssueList)
	issueIDs := make([]int64, len(issues))
	for i, issue := range issues {
		issueIDs[i] = issue.ID
	}
	assert.Contains(t, issueIDs, int64(1))
	assert.NotContains(t, issueIDs, int64(4))
	assert.Equal(t, len(issues), ctx.Data["Page"].(*context.Pagination).Paginater.Total())
}
