//go:build !linux

package provider

import (
	"fmt"
	"runtime"
)

// agySecretServiceAvailable: only Linux has one.
var agySecretServiceAvailable = func() bool { return false }

func newAgySecretService(string) (agyKeyring, error) {
	return nil, fmt.Errorf("blackpie doesn't use the Secret Service on %s", runtime.GOOS)
}
