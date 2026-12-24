package web

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestNewAccountViewPrefersNameThenEmail(t *testing.T) {
	cases := []struct {
		name    string
		account Account
		want    AccountView
	}{
		{"name wins", Account{Name: "linh tinh", Email: "x@example.test"}, AccountView{Label: "linh tinh", Initial: "L"}},
		{"email fallback", Account{Email: "dev@example.test"}, AccountView{Label: "dev@example.test", Initial: "D"}},
		{"blank name uses email", Account{Name: "  ", Email: "ops@example.test"}, AccountView{Label: "ops@example.test", Initial: "O"}},
		{"nothing to show", Account{}, AccountView{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewAccountView(tc.account); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestNewPageReadsAccountFromRequestContext(t *testing.T) {
	ctx := WithAccount(context.Background(), Account{Name: "Ánh Dương"})
	req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	page := NewPage(testBundle(t), req, "", "")
	if page.Account.Label != "Ánh Dương" || page.Account.Initial != "Á" {
		t.Fatalf("account = %+v", page.Account)
	}
}

func TestNewPageHasNoAccountWithoutSession(t *testing.T) {
	page := NewPage(testBundle(t), httptest.NewRequest("GET", "/", nil), "", "")
	if page.Account != (AccountView{}) {
		t.Fatalf("account = %+v, want empty", page.Account)
	}
}

func testBundle(t *testing.T) *i18n.Bundle {
	t.Helper()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}
