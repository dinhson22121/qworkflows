package web

import (
	"net/http/httptest"
	"testing"
)

func TestNewBuildVersionShortensPseudoVersionToCommit(t *testing.T) {
	got := NewBuildVersion("v0.0.0-20261224120000-79ea736abcde")
	if got.Label != "79ea736" || got.Title != "v0.0.0-20261224120000-79ea736abcde" {
		t.Fatalf("got %+v", got)
	}
}

func TestNewBuildVersionKeepsReleaseTag(t *testing.T) {
	got := NewBuildVersion(" v1.4.0 ")
	if got.Label != "v1.4.0" || got.Title != "v1.4.0" {
		t.Fatalf("got %+v", got)
	}
}

func TestNewBuildVersionHiddenWhenUnknownOrEmpty(t *testing.T) {
	for _, raw := range []string{"", "  ", "unknown", "(devel)"} {
		if got := NewBuildVersion(raw); got != (BuildVersion{}) {
			t.Errorf("NewBuildVersion(%q) = %+v, want empty", raw, got)
		}
	}
}

func TestSetBuildVersionFeedsNewPage(t *testing.T) {
	t.Cleanup(func() { SetBuildVersion("") })
	SetBuildVersion("v0.0.0-20261224120000-79ea736abcde")
	page := NewPage(testBundle(t), httptest.NewRequest("GET", "/", nil), "", "")
	if page.Version.Label != "79ea736" {
		t.Fatalf("page version = %+v", page.Version)
	}
}
