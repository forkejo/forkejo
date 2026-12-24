// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package mirror

import (
	"context"
	"os"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/modules/log"
	"forgejo.org/modules/repository"
)

// writeHostKeys writes the pinned host keys of the push mirror to a temporary known_hosts file.
// The path is empty if the push mirror has none.
func writeHostKeys(ctx context.Context, m *repo_model.PushMirror) (path string, remove func(), err error) {
	if m.PublicKey == "" {
		return "", func() {}, nil
	}
	if err := m.LoadHostKeys(ctx); err != nil {
		return "", nil, err
	}
	if m.HostKeys == "" {
		return "", func() {}, nil
	}

	f, err := os.CreateTemp("", m.RemoteName+"_known_hosts")
	if err != nil {
		return "", nil, err
	}
	remove = func() {
		if err := os.Remove(f.Name()); err != nil {
			log.Error("os.Remove: %v", err)
		}
	}
	_, err = f.WriteString(m.HostKeys)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		remove()
		return "", nil, err
	}
	return f.Name(), remove, nil
}

func pushMirrorWikiRemoteURL(ctx context.Context, m *repo_model.PushMirror, addr string) (string, error) {
	knownHostsPath, remove, err := writeHostKeys(ctx, m)
	if err != nil {
		return "", err
	}
	defer remove()
	if knownHostsPath == "" {
		return repository.WikiRemoteURL(ctx, addr), nil
	}
	return repository.WikiRemoteURLWithHostKeys(ctx, addr, knownHostsPath), nil
}
