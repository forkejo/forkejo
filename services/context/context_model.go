// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package context

import (
	"slices"

	"forgejo.org/models/unit"
	"forgejo.org/services/authz"
)

// IsUserSiteAdmin returns true if current user is a site admin
func (ctx *Context) IsUserSiteAdmin() bool {
	return ctx.IsSigned && ctx.Doer.IsAdmin && ctx.Reducer().AllowAdminOverride()
}

// Reducer returns the limits of the used credentials, like APIAuthorization sets them for API v1
func (ctx *Context) Reducer() authz.AuthorizationReducer {
	if ctx.Authentication != nil {
		if reducer := ctx.Authentication.Reducer(); reducer != nil {
			return reducer
		}
		if hasScope, scope := ctx.Authentication.Scope().Get(); hasScope {
			if publicOnly, err := scope.PublicOnly(); err != nil || publicOnly {
				return &authz.PublicReposAuthorizationReducer{}
			}
		}
	}
	return &authz.AllAccessAuthorizationReducer{}
}

// IsUserRepoAdmin returns true if current user is admin in current repo
func (ctx *Context) IsUserRepoAdmin() bool {
	return ctx.Repo.IsAdmin()
}

// IsUserRepoWriter returns true if current user has write privilege in current repo
func (ctx *Context) IsUserRepoWriter(unitTypes []unit.Type) bool {
	return slices.ContainsFunc(unitTypes, ctx.Repo.CanWrite)
}
