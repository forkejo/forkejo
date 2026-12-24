// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package repo

import (
	"context"
	"net"
	"slices"
	"strings"

	"forgejo.org/modules/git"
	giturl "forgejo.org/modules/git/url"
	"forgejo.org/modules/util"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const maxPushMirrorHostKeysSize = 8192

// SetHostKeys sets the SSH host keys that the remote may present, one per line: a public key, a known_hosts entry of the
// remote or a @cert-authority entry. Blank text changes nothing, so that keys can't be removed by accident.
func (m *PushMirror) SetHostKeys(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	remote, err := giturl.Parse(m.RemoteAddress)
	if err != nil {
		return err
	}
	if m.PublicKey == "" || remote.Scheme != "ssh" {
		return util.NewInvalidArgumentErrorf("the mirror doesn't use SSH authentication")
	}

	var hostKeys strings.Builder
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entry, err := toKnownHostsEntry(line, remote)
		if err != nil {
			return err
		}
		hostKeys.WriteString(entry)
	}
	if hostKeys.Len() == 0 {
		return util.NewInvalidArgumentErrorf("no key found")
	}
	// Not the size of the text, so that everything that is stored can be loaded again
	if hostKeys.Len() > maxPushMirrorHostKeysSize {
		return util.NewInvalidArgumentErrorf("more than %d bytes", maxPushMirrorHostKeysSize)
	}
	m.HostKeys = hostKeys.String()
	return nil
}

// toKnownHostsEntry returns a known_hosts entry that applies to every host, because it is only used for this remote.
func toKnownHostsEntry(line string, remote *giturl.GitURL) (string, error) {
	marker, hosts := "", []string{"*"}
	key, _, options, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil || len(options) > 0 {
		marker, hosts, key, _, _, err = ssh.ParseKnownHosts([]byte(line))
		if err != nil {
			return "", util.NewInvalidArgumentErrorf("not a public key: %s", line)
		}
	}

	if _, isCertificate := key.(*ssh.Certificate); isCertificate {
		return "", util.NewInvalidArgumentErrorf("a certificate instead of a key: %s", line)
	}
	isExcluded := func(host string) bool { return strings.HasPrefix(host, "!") }
	if !slices.ContainsFunc(hosts, func(host string) bool { return isHostOfRemote(host, remote) }) || slices.ContainsFunc(hosts, isExcluded) {
		return "", util.NewInvalidArgumentErrorf("not an entry for %s, write * instead of the host name if the key belongs to it: %s", remote.Hostname(), line)
	}

	entry := "* " + string(ssh.MarshalAuthorizedKey(key))
	switch marker {
	case "":
		return entry, nil
	case "cert-authority":
		return "@cert-authority " + entry, nil
	default:
		return "", util.NewInvalidArgumentErrorf("unsupported marker: %s", line)
	}
}

func isHostOfRemote(host string, remote *giturl.GitURL) bool {
	port := remote.Port()
	if port == "" {
		port = "22"
	}
	return host == "*" || strings.EqualFold(host, remote.Hostname()) ||
		strings.EqualFold(host, knownhosts.Normalize(net.JoinHostPort(remote.Hostname(), port)))
}

// The keys are stored next to the address of the remote. Git ignores sections that it doesn't know.
func (m *PushMirror) hostKeysConfig() string {
	return "forkejo." + m.RemoteName + ".hostKeys"
}

// LoadHostKeys loads the pinned host keys. HostKeys stays empty if the push mirror has none.
func (m *PushMirror) LoadHostKeys(ctx context.Context) error {
	repo := m.GetRepository(ctx)
	if repo == nil {
		return util.NewNotExistErrorf("repository %d of push mirror %d does not exist", m.RepoID, m.ID)
	}
	hostKeys, _, err := git.NewCommand(ctx, "config", "--local", "--get").AddDynamicArguments(m.hostKeysConfig()).RunStdString(&git.RunOpts{Dir: repo.RepoPath()})
	if git.IsErrorExitCode(err, 1) {
		m.HostKeys = ""
		return nil
	} else if err != nil {
		return err
	}
	m.HostKeys = ""
	if err := m.SetHostKeys(hostKeys); err != nil {
		return err
	}
	if m.HostKeys == "" {
		return util.NewInvalidArgumentErrorf("the pinned host keys of push mirror %d are empty", m.ID)
	}
	return nil
}

// SaveHostKeys stores the host keys that SetHostKeys has set.
func (m *PushMirror) SaveHostKeys(ctx context.Context) error {
	repo := m.GetRepository(ctx)
	if repo == nil {
		return util.NewNotExistErrorf("repository %d of push mirror %d does not exist", m.RepoID, m.ID)
	}
	_, _, err := git.NewCommand(ctx, "config", "--local", "--replace-all").AddDynamicArguments(m.hostKeysConfig(), m.HostKeys).RunStdString(&git.RunOpts{Dir: repo.RepoPath()})
	return err
}

// DeleteHostKeys removes the stored host keys of a push mirror that is being deleted.
func (m *PushMirror) DeleteHostKeys(ctx context.Context) error {
	_, _, err := git.NewCommand(ctx, "config", "--local", "--unset-all").AddDynamicArguments(m.hostKeysConfig()).RunStdString(&git.RunOpts{Dir: m.Repo.RepoPath()})
	if git.IsErrorExitCode(err, 5) {
		return nil
	}
	return err
}
