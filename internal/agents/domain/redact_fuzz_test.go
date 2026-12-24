package domain

import (
	"testing"
	"unicode/utf8"
)

func FuzzRedactCommands(f *testing.F) {
	for _, seed := range []string{
		"curl -u a:b", "curl \\\n-u 'a:", `{"command":"curl -u \"a:b\" x\n`, "mysql -p\"", "docker login -p=", "sshpass -p \\",
		"redis-cli -a \\\r\n", "curl curl -x curl -u", "`curl -U :`", "bash -c \"mysql -p", "curl -u \\\"", "\xff curl -u \xfe:\xfd", "curl '\\", "\"curl\" -u a:b",
		`["curl","-u","a:b"]`, `[\"mysql\", \"-p`, "['sshpass',\n#x\n'-p',", `openssl -passin pass:`, "\t@-curl -u a:b", "cmd=curl -u a:", "you can curl h -u a:", `curl "$(a "$($($($($($($($($(`, "docker login -u $(a '", "curl -d `x -u", "find . -name \\\"mysql\\\" -p", "sudo ,\n\"curl\",",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		cut := len(text) / 2
		(LineState{}).After(text[:cut]).Redact(text[cut:])
		got := Redact(text)
		if utf8.ValidString(text) && !utf8.ValidString(got) {
			t.Fatalf("Redact(%q) = %q is not valid UTF-8", text, got)
		}
		if start, open := OpenCommand(text); open && (start < 0 || start > len(text)) {
			t.Fatalf("OpenCommand(%q) start %d", text, start)
		}
	})
}
