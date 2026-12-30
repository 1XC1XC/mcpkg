//go:build !linux

package profiles

import "sync"

// On non-Linux targets, serialize mutations within this process. Cross-process
// locking remains Linux-only, so callers should not run concurrent CLIs.
var profileMutex sync.Mutex

func Lock(name string) (func(), error) {
	profileMutex.Lock()
	return profileMutex.Unlock, nil
}
