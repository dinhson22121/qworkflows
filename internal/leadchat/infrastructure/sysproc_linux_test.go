package infrastructure

import (
	"syscall"
	"testing"
)

func TestNewSysProcAttrKillsChildWhenDashboardDiesOnLinux(t *testing.T) {
	attr := newSysProcAttr()

	if attr.Pdeathsig != syscall.SIGKILL {
		t.Fatalf("Pdeathsig = %v, want SIGKILL", attr.Pdeathsig)
	}
}
