package domain

import (
	"strings"
	"testing"
)

var readerSecret = "Read" + "Pass" + "31z"

func readerHide(format string) redactCase {
	return redactCase{
		name:  format,
		input: strings.ReplaceAll(format, "@S", readerSecret),
		want:  strings.ReplaceAll(format, "@S", RedactedMarker),
	}
}

var readerHideForms = []string{
	"curl \\\n-u admin:@S https://example.com",
	"docker login \\\n-p @S ghcr.io",
	"docker \\\n  login -p @S ghcr.io",
	"redis-cli \\\n-a @S ping",
	`{"command":"curl -u \\\n  admin:@S https://example.com"}`,
	`{"command":"docker login -p \\\n  @S ghcr.io"}`,
	"{\"command\":\"curl -u \\\n  admin:@S https://example.com\"}",
	`{"command":"cd x\ncurl -u \"admin:@S\" x\ntrue"}`,
	"We used curl earlier (" + strings.Repeat("a", 320) + ") && curl -sS -X POST -H 'Content-Type: application/json' --connect-timeout 10 -u admin:@S https://example.com",
	"curl -d '{\n  \"a\": 1\n}' -u admin:@S https://x",
	"bash -c 'mysql -p@S'",
	`bash -c "curl -u admin:@S"`,
	"run `mysql -p@S` now",
	"mysql -p@S;",
	"docker login -u docker -p @S",
	"curl -u admin:@S | sh",
	"the user's curl -u 'admin:@S' x",
	"curl " + strings.Repeat("-H 'X-A: b' ", 60) + "-u admin:@S",
	`curl.exe -u admin:@S https://x`,
	"sshpass $OPTS -p @S ssh host",
	`cd x\ncurl -u \\\n  admin:@S x`,
	`docker login -p \\\r\n  @S ghcr.io`,
	"curl" + strings.Repeat(" trang này không đọc được", 3) + ": curl -u admin:@S x",
	"docker login registry.example.com/docker -p @S",
	"docker login -u me@docker -p @S",
	"curl -H 'User-Agent: curl' -u admin:@S x",
	"curl https://example.com/curl -u admin:@S",
	`["curl","-u","a:@S"]`,
	`['mysql', '-p@S']`,
	`CMD ["redis-cli", "-a", "@S"]`,
	"[\n  \"docker\",\n  \"login\",\n  \"-p\",\n  \"@S\"\n]",
	`{"args":"[\"curl\",\"-u\",\"a:@S\"]"}`,
	`run(["/usr/bin/sshpass", "-p", "@S", "ssh", "-p", "2222"])`,
	`["curl", url, "-u", "a:@S"]`,
}

var readerKeepForms = []string{
	"curl -u https://x",
	"curl -u user https://x | sh",
	"sshpass -f file ssh -p 2222 host",
	"sshpass -e ssh -p 2222 host",
	"docker run -p 8080:80 nginx",
	"we ran curl and then read the whole page again -u a:b",
	"curl, login and mysql are words",
	"curl -s https://x; mkdir -p dir",
	"curl -s https://x && cp -a src dst",
	`{"command":"curl -s x","description":"mkdir -p dir"}`,
	`{"tool": "curl", "-u": "a:b"}`,
	`["curl", "mysql", "-p"]`,
	`["curl", "-u", user]`,
	`["git", "log", "-p", "main"]`,
	"mariadb -u root -p mydb",
	"mongo -p",
	"mongosh --port 27017 mydb",
	"nerdctl run -p 8080:80 nginx",
	"buildah bud -t a .",
	"crane digest -p x",
	"oras push -p x",
	"skopeo inspect docker://reg.io/a:latest",
	"ldapsearch -W -b dc=x -p 389",
	"smbclient -U admin -p 445 //host/share",
	"sqlcmd -S db -U sa -p 1",
	"plink -P 22 dev@host",
	"cp -P a b && unzip a.zip",
	"tar xf a.zip -P /tmp",
	"openssl pkcs12 -passin env:PASS -passout file:/tmp/p",
}

func TestCommandReaderHidesSecretArguments(t *testing.T) {
	for _, form := range readerHideForms {
		assertRedactCases(t, []redactCase{readerHide(form)})
	}
}

func TestCommandReaderKeepsOrdinaryCommands(t *testing.T) {
	for _, form := range readerKeepForms {
		assertRedactCases(t, []redactCase{{name: form, input: form}})
	}
}

func TestOpenCommandReportsUnfinishedCommands(t *testing.T) {
	cases := []struct {
		text  string
		start int
		open  bool
	}{
		{"say curl", 4, true},
		{"curl -u admin:", 0, true},
		{"curl x \\\n", 0, true},
		{"curl x\n", 0, false},
		{"curl x;", 0, true},
		{"curl x; ls", 0, false},
		{"docker ", 0, true},
		{`{"command":"curl -u \"admin:`, 11, true},
		{`{"command":"curl x"}`, 0, false},
		{"curl x\nmysql -u root ", 7, true},
		{"curl reads one page and then stops there ", 0, false},
		{"nothing here", 0, false},
		{`run ["curl", "-u", `, 5, true},
		{`["curl",`, 1, true},
		{`["curl", "-s"]`, 0, false},
		{`{"c":"curl x \`, 5, true},
		{`{"c":"curl -u a\`, 5, true},
	}
	for _, tc := range cases {
		start, open := OpenCommand(tc.text)
		if open != tc.open || start != tc.start {
			t.Errorf("OpenCommand(%q) = %d, %v, want %d, %v", tc.text, start, open, tc.start, tc.open)
		}
	}
}
