package web

import (
	"context"
	"strings"
	"unicode/utf8"
)

type Account struct {
	Name  string
	Email string
}

type AccountView struct {
	Label   string
	Initial string
}

type accountContextKey struct{}

func WithAccount(ctx context.Context, account Account) context.Context {
	return context.WithValue(ctx, accountContextKey{}, account)
}

func accountFrom(ctx context.Context) (Account, bool) {
	account, ok := ctx.Value(accountContextKey{}).(Account)
	return account, ok
}

func AccountFromContext(ctx context.Context) (Account, bool) {
	return accountFrom(ctx)
}

func NewAccountView(account Account) AccountView {
	label := strings.TrimSpace(account.Name)
	if label == "" {
		label = strings.TrimSpace(account.Email)
	}
	if label == "" {
		return AccountView{}
	}
	initial, _ := utf8.DecodeRuneInString(label)
	return AccountView{Label: label, Initial: strings.ToUpper(string(initial))}
}
