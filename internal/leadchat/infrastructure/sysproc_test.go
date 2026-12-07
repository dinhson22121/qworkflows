//go:build !linux && !windows

package infrastructure

import "testing"

func TestNewSysProcAttrStartsChildInOwnProcessGroup(t *testing.T) {
	attr := newSysProcAttr()

	if !attr.Setpgid {
		t.Fatal("child must run in its own process group")
	}
}
