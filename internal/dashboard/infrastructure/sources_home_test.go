package infrastructure

import "testing"

func TestShortenHomePathKeepsAnEmptyPathEmpty(t *testing.T) {
	if got := shortenHomePath("", "/home/u"); got != "" {
		t.Fatalf("shortenHomePath(\"\") = %q, want empty", got)
	}
}
