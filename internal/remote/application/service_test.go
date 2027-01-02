package application

import (
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

var t0 = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)

type fixture struct {
	service   *Service
	store     *memStore
	authority *fakeAuthority
	audit     *recorder
	clock     *clock
	observed  []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{store: &memStore{}, authority: &fakeAuthority{}, audit: &recorder{}, clock: &clock{now: t0}}
	f.service = NewService(f.store, f.authority, f.audit, f.clock.Now)
	f.service.OnChange(func(fp string) { f.observed = append(f.observed, fp) })
	if err := f.service.Open("home.example.net"); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return f
}

func (f *fixture) add(t *testing.T, name string, access domain.Access) (string, domain.Device) {
	t.Helper()
	added, err := f.service.AddDevice(name, access, domain.KindOther)
	if err != nil {
		t.Fatalf("AddDevice() error = %v", err)
	}
	token, device := added.Token, added.Device
	return token, device
}

func TestAddDeviceStoresOnlyPublicRecordAndAllowsAdmission(t *testing.T) {
	f := newFixture(t)
	_, device := f.add(t, "Laptop", domain.AccessWrite)

	got, err := f.service.Admit(device.Fingerprint, t0.Add(time.Minute))

	if err != nil || got.Name != "Laptop" || got.Access != domain.AccessWrite {
		t.Fatalf("Admit() = %+v, %v", got, err)
	}
	if f.store.state.Devices[0].Fingerprint != device.Fingerprint {
		t.Fatal("device record not saved")
	}
}

func TestAddDeviceRejectsUnsafeNameWithoutIssuing(t *testing.T) {
	f := newFixture(t)

	_, err := f.service.AddDevice(`Bob"; rm -rf`, domain.AccessView, domain.KindWindows)

	if !errors.Is(err, domain.ErrInvalidName) || f.authority.issued != 0 {
		t.Fatalf("err = %v issued = %d", err, f.authority.issued)
	}
}

func TestDownloadIsOneTimeAndExpires(t *testing.T) {
	f := newFixture(t)
	token, _ := f.add(t, "Phone", domain.AccessView)

	if _, err := f.service.ReadDownload(token, "file"); err != nil {
		t.Fatalf("first ReadDownload() error = %v", err)
	}
	if _, err := f.service.ReadDownload(token, "file"); !errors.Is(err, ErrDownloadGone) {
		t.Fatalf("second ReadDownload() error = %v", err)
	}

	expiredToken, _ := f.add(t, "Tablet", domain.AccessView)
	f.clock.now = t0.Add(downloadTTL)
	if _, err := f.service.ReadDownload(expiredToken, "file"); !errors.Is(err, ErrDownloadGone) {
		t.Fatalf("expired ReadDownload() error = %v", err)
	}
}

func TestAdmitRefusesUnknownExpiredAndBlockedDevices(t *testing.T) {
	f := newFixture(t)
	_, device := f.add(t, "Laptop", domain.AccessWrite)

	if _, err := f.service.Admit("unknown", t0); !errors.Is(err, domain.ErrDeviceNotAllowed) {
		t.Fatalf("unknown device error = %v", err)
	}
	if _, err := f.service.Admit(device.Fingerprint, device.Expires); !errors.Is(err, domain.ErrDeviceNotAllowed) {
		t.Fatalf("expired device error = %v", err)
	}
	if err := f.service.SetBlocked(true); err != nil {
		t.Fatalf("SetBlocked() error = %v", err)
	}
	if _, err := f.service.Admit(device.Fingerprint, t0); !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked device error = %v", err)
	}
	if err := f.service.SetBlocked(false); err != nil {
		t.Fatalf("SetBlocked(false) error = %v", err)
	}
	if _, err := f.service.Admit(device.Fingerprint, t0); err != nil {
		t.Fatalf("after allow: %v", err)
	}
}

func TestBlockObservesEveryDevice(t *testing.T) {
	f := newFixture(t)
	_, a := f.add(t, "A", domain.AccessView)
	_, b := f.add(t, "B", domain.AccessWrite)

	if err := f.service.SetBlocked(true); err != nil {
		t.Fatalf("SetBlocked() error = %v", err)
	}

	if len(f.observed) != 2 || f.observed[0] != a.Fingerprint || f.observed[1] != b.Fingerprint {
		t.Fatalf("observed = %v", f.observed)
	}
}

func TestLoweringToViewAndRemovalObserveDevice(t *testing.T) {
	f := newFixture(t)
	_, device := f.add(t, "Laptop", domain.AccessWrite)

	if err := f.service.SetAccess(device.ID, domain.AccessView); err != nil {
		t.Fatalf("SetAccess() error = %v", err)
	}
	if err := f.service.SetAccess(device.ID, domain.AccessWrite); err != nil {
		t.Fatalf("raising access error = %v", err)
	}
	if len(f.observed) != 1 {
		t.Fatalf("raising access observed connections: %v", f.observed)
	}
	if err := f.service.Remove(device.ID); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	if len(f.observed) != 2 || f.observed[1] != device.Fingerprint {
		t.Fatalf("observed = %v", f.observed)
	}
	if _, err := f.service.Admit(device.Fingerprint, t0); !errors.Is(err, domain.ErrDeviceNotAllowed) {
		t.Fatalf("removed device error = %v", err)
	}
}

func TestChangesOnUnknownDeviceFail(t *testing.T) {
	f := newFixture(t)

	if err := f.service.SetAccess("missing", domain.AccessView); !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Fatalf("SetAccess() error = %v", err)
	}
	if err := f.service.Remove("missing"); !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Fatalf("Remove() error = %v", err)
	}
}

func TestFailedSaveLeavesIndexUnchanged(t *testing.T) {
	f := newFixture(t)
	f.store.saveErr = errStoreDown

	_, err := f.service.AddDevice("Laptop", domain.AccessWrite, domain.KindOther)

	if !errors.Is(err, errStoreDown) || len(f.service.Devices()) != 0 {
		t.Fatalf("err=%v devices=%d", err, len(f.service.Devices()))
	}
}

func TestOpenRotatesServerCAOnlyWhenHostChanges(t *testing.T) {
	f := newFixture(t)

	if err := f.service.Open("home.example.net"); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := f.service.Open("other.example.net"); err != nil {
		t.Fatalf("Open(new host) error = %v", err)
	}

	if len(f.authority.rotated) != 3 || f.authority.rotated[0] != true || f.authority.rotated[1] != false || f.authority.rotated[2] != true {
		t.Fatalf("rotated = %v", f.authority.rotated)
	}
}

func TestTouchAuditsFirstConnectionOnlyAndKeepsLastSeen(t *testing.T) {
	f := newFixture(t)
	_, device := f.add(t, "Laptop", domain.AccessWrite)

	f.service.Touch(device.Fingerprint, "203.0.113.5:4000", t0.Add(time.Minute))
	f.service.Touch(device.Fingerprint, "203.0.113.6:4001", t0.Add(2*time.Minute))

	var firsts int
	for _, e := range f.audit.events {
		if e == "first-connection" {
			firsts++
		}
	}
	if firsts != 1 {
		t.Fatalf("first-connection audits = %d", firsts)
	}
	listed := f.service.Devices()
	if listed[0].LastAddr != "203.0.113.6:4001" {
		t.Fatalf("LastAddr = %q", listed[0].LastAddr)
	}
}

func TestOpenFailsWhenStoreCannotSave(t *testing.T) {
	store := &memStore{saveErr: errStoreDown}
	service := NewService(store, &fakeAuthority{}, &recorder{}, time.Now)

	if err := service.Open("home.example.net"); !errors.Is(err, errStoreDown) {
		t.Fatalf("Open() error = %v", err)
	}
}
