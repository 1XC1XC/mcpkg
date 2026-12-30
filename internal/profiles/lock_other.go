//go:build !linux

package profiles

import (
	"fmt"
	"sync"
)

// Per-name in-process locks; cross-process locking is supported on Linux.
var profileLocks sync.Map

func Lock(name string) (func(), error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("invalid profile name %q", name)
	}
	return lock(name)
}

func lock(name string) (func(), error) {
	value, _ := profileLocks.LoadOrStore(name, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock, nil
}
