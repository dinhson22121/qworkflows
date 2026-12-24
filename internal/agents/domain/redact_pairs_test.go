package domain

import "testing"

var pairHideForms = []string{
	"docker exec $(docker ps -q) /usr/bin/mysql -p@S",
	`{"command":"sh -c '/usr/local/bin/az login -p \"@S\"'"}`,
	`{"command":"bash -c 'az login -p @S'","timeout":1}`,
	`{"command":"echo a\nCommand:smbclient //host/share --user=admin%@S"}`,
	`{"command":"\t/usr/bin/mysql -u root -p@S db"}`,
	`{"command":"\t-sudo docker exec db ./bin/sqlcmd -S db -U sa -P@S -Q x"}`,
	"ssh host /usr/bin/mysql -u root -p@S",
	"docker exec db /usr/bin/mysql -u root -p@S",
	"docker exec db mongosh mydb -u admin -p @S",
	"\t@/usr/bin/curl -u admin:@S https://x",
	"you can curl localhost -uadmin:@S",
	"you can curl localhost -su admin:@S",
	"you can curl localhost -U proxy:@S",
	"you can curl localhost --proxy-user proxy:@S",
	"please run mysql mydb -Bp@S",
	`curl -d $(echo \') -u admin:@S https://example.com`,
	`curl -d $(echo \)) -u admin:@S https://example.com`,
	`echo 'foo\' && docker login -p '@S'`,
}

func TestRoundSixForms(t *testing.T) {
	for _, form := range pairHideForms {
		assertRedactCases(t, []redactCase{readerHide(form)})
	}
}
