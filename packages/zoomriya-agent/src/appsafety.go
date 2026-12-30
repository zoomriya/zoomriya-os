package main

// The keys App Center trusts (design §6.9): zoomriya-base's app-keys, one
// "ed25519 <base64> <name>" a line. Only a package signed by one of them
// installs. There is no revocation list and no record of releases the box
// has had (decided 15 December 2026): an app's problem is answered with a
// newer release, and Restore goes back only to a release the box kept.

import (
	"crypto/ed25519"

	"zoomriya.com/os/zoomriya-agent/zapp"
)

// trustedKeys: the keys in app-keys.
func (a *Agent) trustedKeys() []ed25519.PublicKey {
	return zapp.ParseKeys(a.readTrimmed(appKeys))
}
