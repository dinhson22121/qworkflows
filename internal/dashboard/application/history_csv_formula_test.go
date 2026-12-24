package application

import "testing"

func TestSanitizeCSVCellNeutralizesFormulasBehindInvisibleLeadingCharacters(t *testing.T) {
	cases := map[string]string{
		"\uFEFF=1+1":       "'\uFEFF=1+1",
		"\u00A0=1+1":       "'\u00A0=1+1",
		"\x0b=1+1":         "'\x0b=1+1",
		"\x0c+cmd":         "'\x0c+cmd",
		"  \t=HYPERLINK()": "'  \t=HYPERLINK()",
		"plain text":       "plain text",
		"":                 "",
	}
	for input, want := range cases {
		if got := SanitizeCSVCell(input); got != want {
			t.Errorf("SanitizeCSVCell(%q) = %q, want %q", input, got, want)
		}
	}
}
