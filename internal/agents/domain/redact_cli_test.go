package domain

import "testing"

var cliPassword = "Quoted" + "Pass" + "99!"

var cliQuotedCases = []redactCase{
	{name: "docker login single quoted password", input: "docker login -u dev -p '" + cliPassword + "' ghcr.io", want: "docker login -u dev -p '" + RedactedMarker + "' ghcr.io"},
	{name: "docker login glued password", input: "docker login -p" + cliPassword + " ghcr.io", want: "docker login -p" + RedactedMarker + " ghcr.io"},
	{name: "podman login double quoted password", input: `podman login -p "` + cliPassword + `" reg.io`, want: `podman login -p "` + RedactedMarker + `" reg.io`},
	{name: "curl double quoted user password", input: `curl -u "admin:` + cliPassword + `" https://api.example.com`, want: `curl -u "admin:` + RedactedMarker + `" https://api.example.com`},
	{name: "curl single quoted user password with spaces", input: "curl -u 'admin:two words here' https://api.example.com", want: "curl -u 'admin:" + RedactedMarker + "' https://api.example.com"},
	{name: "curl user equals password", input: "curl --user=admin:" + cliPassword + " https://api.example.com", want: "curl --user=admin:" + RedactedMarker + " https://api.example.com"},
	{name: "curl quoted user equals password", input: `curl --user="admin:` + cliPassword + `" https://x.io`, want: `curl --user="admin:` + RedactedMarker + `" https://x.io`},
	{name: "curl quoted password starting with dash", input: `curl -u "admin:-` + cliPassword + `" https://x.io`, want: `curl -u "admin:` + RedactedMarker + `" https://x.io`},
	{name: "redis cli single quoted password", input: "redis-cli -a '" + cliPassword + "' ping", want: "redis-cli -a '" + RedactedMarker + "' ping"},
	{name: "redis cli quoted password with spaces", input: "redis-cli -a 'two words here' ping", want: "redis-cli -a '" + RedactedMarker + "' ping"},
	{name: "sshpass single quoted password", input: "sshpass -p '" + cliPassword + "' ssh host", want: "sshpass -p '" + RedactedMarker + "' ssh host"},
	{name: "sshpass glued password", input: "sshpass -p" + cliPassword + " ssh host", want: "sshpass -p" + RedactedMarker + " ssh host"},
	{name: "mysql single quoted glued password", input: "mysql -u root -p'" + cliPassword + "' mydb", want: "mysql -u root -p'" + RedactedMarker + "' mydb"},
	{name: "mysql double quoted password with spaces", input: `mysql -p"two words" db`, want: `mysql -p"` + RedactedMarker + `" db`},
	{name: "option quoted password starting with dash", input: `--password "-two words"`, want: `--password "` + RedactedMarker + `"`},
	{name: "sshpass flag after password is kept", input: "sshpass -p --verbose ssh host", want: "sshpass -p --verbose ssh host"},
}

func TestCLIQuotedAndEqualsFormsAreHidden(t *testing.T) {
	assertRedactCases(t, cliQuotedCases)
}
