// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package structs

import "time"

// CreatePushMirrorOption represents need information to create a push mirror of a repository.
type CreatePushMirrorOption struct {
	RemoteAddress  string `json:"remote_address"`
	RemoteUsername string `json:"remote_username"`
	RemotePassword string `json:"remote_password"`
	Interval       string `json:"interval"`
	SyncOnCommit   bool   `json:"sync_on_commit"`
	UseSSH         bool   `json:"use_ssh"`
	BranchFilter   string `json:"branch_filter"`
	// Host keys that the remote may present, as public keys or known_hosts entries. Only with use_ssh.
	// Without them, the first host key that is seen is trusted. Keys in the global known_hosts file of the server are always accepted.
	SSHHostKeys []string `json:"ssh_host_keys"`
}

// PushMirror represents information of a push mirror
// swagger:model
type PushMirror struct {
	RepoName      string `json:"repo_name"`
	RemoteName    string `json:"remote_name"`
	RemoteAddress string `json:"remote_address"`
	// swagger:strfmt date-time
	CreatedUnix time.Time `json:"created"`
	// swagger:strfmt date-time
	LastUpdateUnix *time.Time `json:"last_update"`
	LastError      string     `json:"last_error"`
	Interval       string     `json:"interval"`
	SyncOnCommit   bool       `json:"sync_on_commit"`
	PublicKey      string     `json:"public_key"`

	BranchFilter string `json:"branch_filter"`
	// Pinned host keys as known_hosts entries, empty if the host key isn't pinned
	SSHHostKeys []string `json:"ssh_host_keys"`
}
