// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package context

import (
	"testing"

	auth_model "forgejo.org/models/auth"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/optional"
	"forgejo.org/services/auth"
	"forgejo.org/services/authz"

	"github.com/stretchr/testify/assert"
)

type testAuthenticationResult struct {
	auth.BaseAuthenticationResult
	scope   optional.Option[auth_model.AccessTokenScope]
	reducer authz.AuthorizationReducer
}

func (*testAuthenticationResult) User() *user_model.User {
	return &user_model.User{IsAdmin: true}
}

func (r *testAuthenticationResult) Scope() optional.Option[auth_model.AccessTokenScope] {
	return r.scope
}

func (r *testAuthenticationResult) Reducer() authz.AuthorizationReducer {
	return r.reducer
}

func TestAllowAdminOverride(t *testing.T) {
	denyingReducer := authz.NewMockAuthorizationReducer(t)
	denyingReducer.On("AllowAdminOverride").Return(false)
	allowAdminOverride := func(authentication auth.AuthenticationResult) bool {
		return (&Context{Authentication: authentication}).Reducer().AllowAdminOverride()
	}

	assert.True(t, allowAdminOverride(nil))
	assert.True(t, allowAdminOverride(&testAuthenticationResult{}))
	assert.True(t, allowAdminOverride(&testAuthenticationResult{
		scope: optional.Some(auth_model.AccessTokenScopeWritePackage),
	}))
	assert.False(t, allowAdminOverride(&testAuthenticationResult{
		scope: optional.Some(auth_model.AccessTokenScope("write:package,public-only")),
	}))
	assert.False(t, allowAdminOverride(&testAuthenticationResult{
		scope:   optional.Some(auth_model.AccessTokenScopeWritePackage),
		reducer: denyingReducer,
	}))
}
