package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidateDeviceNameAcceptsSafeNames(t *testing.T) {
	for _, name := range []string{"Laptop", "Owner PC", "ipad-2.v1", "a_b"} {
		if _, err := ValidateDeviceName(name); err != nil {
			t.Fatalf("%q rejected: %v", name, err)
		}
	}
}

func TestValidateDeviceNameRejectsUnsafeNames(t *testing.T) {
	bad := []string{"", "   ", `Bob"`, "a'b", "x;rm", "<b>", "a$b", "`cmd`", "-leading", strings.Repeat("a", MaxDeviceNameRunes+1), "tab\there"}
	for _, name := range bad {
		if _, err := ValidateDeviceName(name); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("%q accepted: %v", name, err)
		}
	}
}

func TestParseAccessAndKind(t *testing.T) {
	if _, err := ParseAccess("write"); err != nil {
		t.Fatalf("ParseAccess(write) error = %v", err)
	}
	if _, err := ParseAccess("admin"); !errors.Is(err, ErrInvalidAccess) {
		t.Fatalf("ParseAccess(admin) error = %v", err)
	}
	if _, err := ParseKind("windows"); err != nil {
		t.Fatalf("ParseKind(windows) error = %v", err)
	}
	if _, err := ParseKind("android"); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("ParseKind(android) error = %v", err)
	}
}

func TestDeviceAccessAndExpiry(t *testing.T) {
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	device := Device{Access: AccessView, Expires: now.Add(time.Hour)}

	if device.CanWrite() || !device.ActiveAt(now) || device.ActiveAt(now.Add(time.Hour)) {
		t.Fatalf("device = %+v", device)
	}
}

func TestFingerprintIsSHA256Hex(t *testing.T) {
	got := Fingerprint([]byte("abc"))
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got != want {
		t.Fatalf("Fingerprint() = %s", got)
	}
}

func TestStateReplaceAndWithoutKeepOthers(t *testing.T) {
	state := State{Host: "h", Devices: []Device{{ID: "1", Access: AccessWrite}, {ID: "2", Access: AccessWrite}}}

	changed := state.Replace(Device{ID: "1", Access: AccessView})
	removed := state.Without("1")

	if changed.Devices[0].Access != AccessView || changed.Devices[1].Access != AccessWrite || len(removed.Devices) != 1 || removed.Devices[0].ID != "2" {
		t.Fatalf("changed=%+v removed=%+v", changed, removed)
	}
	if state.Devices[0].Access != AccessWrite {
		t.Fatal("Replace mutated the original state")
	}
}
