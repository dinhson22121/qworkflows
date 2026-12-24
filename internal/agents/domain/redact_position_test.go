package domain

import (
	"strings"
	"testing"
)

var positionHideForms = []string{
	"docker login -u $(whoami) -p @S",
	"docker login -u `whoami` -p @S",
	"curl -d $(cat payload.json) -u admin:@S https://example.com",
	"mysql -h $(cat host) -u root -p@S",
	"redis-cli -h $(cat host) -a @S",
	"curl -d \"$(echo \"a b\")\" -u admin:@S x",
	"curl -d $(cat $(ls a)) -u admin:@S x",
	"x=$(curl -u admin:@S)/y",
	"echo $(mysql -p@S) done",
	"run `mysql -p@S` now",
	"exec.Command(\"docker\", \"login\", \"-u\", \"alice\", \"-p\", `@S`)",
	`{"command":"` + strings.Repeat(`echo a\n`, 400) + `docker login\t-p\t@S"}`,
	"Run this: curl https://x -u admin:@S",
	"then curl https://x -u admin:@S",
	"sudo -u root mysql -p@S db",
	"env A=1 B=2 curl x -u a:@S",
	"timeout 10 curl x -u a:@S",
	"docker exec -it db mysql -u root -p@S",
	"kubectl exec -it db -- mysql db -p@S",
	"$ curl x -u a:@S",
	"- curl -u a:@S",
	"docker run -it mysql -p@S",
	"find . -exec curl -u a:@S {} ;",
	"echo curl -u a:@S",
	"**curl -u a:@S x**",
}

var positionKeepForms = []string{
	"find /var/lib/mysql -type f -print",
	"go test ./internal/mysql -parallel 4",
	"go test ./internal/mongo -v -cpuprofile=cpu.out",
	"find /usr/bin/redis-cli -maxdepth 1",
	"mongodump -host localhost -port 27017",
	"find . -name mysql -print",
	`find . -name "mysql" -print`,
	`["find", ".", "-name", "mysql", "-print"]`,
	"go test mysql -parallel 4",
	"git log -p curl",
	"ssh -i ~/.ssh/mysql -p 22 host",
	"sudo find . -name mysql -print",
}

func TestCommandPositionHidesAndKeeps(t *testing.T) {
	for _, form := range positionHideForms {
		assertRedactCases(t, []redactCase{readerHide(form)})
	}
	for _, form := range positionKeepForms {
		assertRedactCases(t, []redactCase{{name: form, input: form}})
	}
}

func TestDashLedSecretsInArgumentListsAreHidden(t *testing.T) {
	dashed := "-" + readerSecret
	for _, input := range []string{
		`["docker", "login", "-u", "alice", "-p", "` + dashed + `"]`,
		`["sshpass", "-p", "` + dashed + `", "ssh", "user@host"]`,
	} {
		want := strings.ReplaceAll(input, dashed, RedactedMarker)
		assertRedactCases(t, []redactCase{{name: input, input: input, want: want}})
	}
}

func TestApostrophesInProseDoNotOpenACommand(t *testing.T) {
	for _, text := range []string{
		"The curl users' guide explains how to configure retries\n\nSecond paragraph.",
		"The curl d'être explains how to configure retries\n\nSecond paragraph.",
		"curl users' guide explains how to configure retries\n\nSecond paragraph.",
		"curl d'être explains\n\nSecond paragraph.",
		"curl -d 'never closed\n\nSecond paragraph.",
	} {
		if _, open := OpenCommand(text); open {
			t.Errorf("OpenCommand(%q) is open", text)
		}
	}
}

func TestLineStateCarriesQuoteAndPositionAcrossACut(t *testing.T) {
	for _, tc := range [][2]string{
		{`{"command":"` + strings.Repeat(`echo a\n`, 300), `docker login\t-p\t` + readerSecret + `"}`},
		{"find . -name ", "mysql -print"},
		{"echo \"a b\" && docker login -u x ", "-p " + readerSecret},
	} {
		full := Redact(tc[0] + tc[1])
		first := Redact(tc[0])
		if got := first + (LineState{}).After(tc[0]).Redact(tc[1]); got != full {
			t.Errorf("split of %q: got %q, want %q", tc[1], got, full)
		}
	}
}
