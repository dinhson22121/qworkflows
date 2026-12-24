package domain

import (
	"strings"
	"testing"
)

const tableMixed = "aB3dE6gH9kL2mN5pQ8r"

var tableHideCases = []redactCase{
	{name: "password colon value", input: "password: hunter2", want: "password: " + RedactedMarker},
	{name: "password equals value", input: "password=hunter2", want: "password=" + RedactedMarker},
	{name: "api key with short value", input: "api_key: abc", want: "api_key: " + RedactedMarker},
	{name: "json token value", input: `"token": "abc"`, want: `"token": "` + RedactedMarker + `"`},
	{name: "authorization bearer keeps scheme", input: "Authorization: Bearer abcdefgh12345", want: "Authorization: Bearer " + RedactedMarker},
	{name: "curl user password", input: "curl -u admin:SuperSecretPass99 https://x.example/a", want: "curl -u admin:" + RedactedMarker + " https://x.example/a"},
	{name: "curl long user password", input: "curl --user admin:SuperSecretPass99 https://x.example/a", want: "curl --user admin:" + RedactedMarker + " https://x.example/a"},
	{name: "docker login password", input: "docker login -p DockerPass123456 ghcr.io", want: "docker login -p " + RedactedMarker + " ghcr.io"},
	{name: "redis cli auth", input: "redis-cli -a RedisSecret9988 ping", want: "redis-cli -a " + RedactedMarker + " ping"},
	{name: "mysql dash p", input: "mysql -pcorgi42 db", want: "mysql -p" + RedactedMarker + " db"},
	{name: "option password", input: "--password hunter2", want: "--password " + RedactedMarker},
	{name: "option token", input: "--token abc123", want: "--token " + RedactedMarker},
	{name: "compound db pass short value", input: "DBPass=s3cret", want: "DBPass=" + RedactedMarker},
	{name: "compound mysql pwd", input: "MYSQL_PWD=x9", want: "MYSQL_PWD=" + RedactedMarker},
	{name: "compound camel pw", input: "dbPw: hunter", want: "dbPw: " + RedactedMarker},
	{name: "compound redis auth", input: "RedisAuth=abc123", want: "RedisAuth=" + RedactedMarker},
	{name: "compound ssh key", input: "SSHKey: abc", want: "SSHKey: " + RedactedMarker},
	{name: "compound ssh key exported and quoted", input: "export SSHKey='" + tableMixed + "'", want: "export SSHKey='" + RedactedMarker + "'"},
	{name: "compound jwt key", input: "jwt_key=" + tableMixed, want: "jwt_key=" + RedactedMarker},
	{name: "weak session with secret-like value", input: "session: " + tableMixed, want: "session: " + RedactedMarker},
	{name: "weak auth with secret-like value", input: "auth: " + tableMixed, want: "auth: " + RedactedMarker},
	{name: "url password with user", input: "https://user:SECRET@host.io/x", want: "https://user:" + RedactedMarker + "@host.io/x"},
	{name: "url password containing at sign", input: "postgres://app:p@ssword123@db.internal:5432/prod", want: "postgres://app:" + RedactedMarker + "@db.internal:5432/prod"},
	{name: "google oauth token", input: "token is ya29.a0AfH6SMB" + strings.Repeat("x", 40), want: "token is " + RedactedMarker},
	{name: "sendgrid key", input: "SG." + strings.Repeat("a", 22) + "." + strings.Repeat("b", 43), want: RedactedMarker},
	{name: "digitalocean token", input: "dop_v1_" + strings.Repeat("ab12", 16), want: RedactedMarker},
	{name: "telegram bot url", input: "https://api.telegram.org/bot123456789:AAH" + strings.Repeat("q", 32) + "/sendMessage", want: "https://api.telegram.org/" + RedactedMarker + "/sendMessage"},
	{name: "strong password yaml line", input: "Password: a, b c", want: "Password: " + RedactedMarker},
	{name: "strong password in object literal", input: "{password: hunter2, n: 1}", want: "{password: " + RedactedMarker + ", n: 1}"},
	{name: "strong password single word value", input: "password: correct", want: "password: " + RedactedMarker},
	{name: "client secret quoted with spaces", input: `client_secret: "x y z"`, want: `client_secret: "` + RedactedMarker + `"`},
	{name: "api key equals short value", input: "api_key = abc", want: "api_key = " + RedactedMarker},
	{name: "password with lowercase phrase is a passphrase", input: "password: correct horse battery", want: "password: " + RedactedMarker},
	{name: "passphrase phrase value", input: "passphrase: correct horse battery staple", want: "passphrase: " + RedactedMarker},
	{name: "schema words listed together are not a type", input: "password: string, required", want: "password: " + RedactedMarker},
	{name: "sshpass dash p value", input: "sshpass -p hunter2 ssh host", want: "sshpass -p " + RedactedMarker + " ssh host"},
	{name: "aws secret access key", input: "AWS_SECRET_ACCESS_KEY=abc123", want: "AWS_SECRET_ACCESS_KEY=" + RedactedMarker},
	{name: "weak yaml block with secret-like body", input: "session: |\n  " + tableMixed + "\nnext: 1", want: "session: " + RedactedMarker + "\nnext: 1"},
}

var tableKeepCases = []redactCase{
	{name: "go composite literal with key field", input: "entry := Item{Key: item.ID, Name: \"alpha\", Active: true}"},
	{name: "js object with key and session fields", input: `const cfg = { key: "status", session: currentId, label: "ok" };`},
	{name: "python key lambda", input: "items.sort(key=lambda x: x.name)"},
	{name: "primary foreign and sort keys", input: "primary_key: true\nforeign_key: user_id\nsort_key: created_at"},
	{name: "token count assignment", input: "token_count = 42"},
	{name: "cookie name assignment", input: `cookie_name = "qw_lang"`},
	{name: "session id with identifier value", input: "session_id: qw_lang_theme_v2"},
	{name: "password hint count", input: "password_hint_count=3"},
	{name: "tokens count", input: "tokens: 1200"},
	{name: "max tokens setting", input: "max_tokens=4096"},
	{name: "quoted tokens input", input: `"tokens_input": 574`},
	{name: "auth switch", input: "auth: enabled"},
	{name: "monkey assignment", input: "monkey = 1"},
	{name: "keyboard flag", input: "keyboard: true"},
	{name: "author name", input: "author: Jane"},
	{name: "passage word", input: "passage"},
	{name: "url with port and path", input: "http://host:8080/path@v1"},
	{name: "clock time", input: "12:30:45"},
	{name: "git remote", input: "git@github.com:org/repo"},
	{name: "primary key phrase", input: "primary key"},
	{name: "sql primary key", input: "PRIMARY KEY (id)"},
	{name: "markdown table row", input: "| name | value |"},
	{name: "equality comparison", input: `if password == "" { return err }`},
	{name: "not equal comparison", input: "password != expected"},
	{name: "regex match operator", input: "password =~ /^x/"},
	{name: "type annotation string", input: "password: string"},
	{name: "type annotation int", input: "password: int"},
	{name: "type annotation bool", input: "token: bool"},
	{name: "go struct field with type", input: "Password string"},
	{name: "prose after token colon", input: "the token: is missing"},
	{name: "token with lowercase phrase stays readable", input: "token: correct horse battery"},
	{name: "credential with lowercase phrase stays readable", input: "credential: correct horse battery"},
	{name: "uuid after session key", input: "session_id: 90300815-ce78-40cf-aa38-392e4200faf7"},
	{name: "word hex id after session key", input: "session: agent-a2dd12e5a322df872"},
	{name: "compound key that is not secret", input: "primary_pass_count: 3"},
	{name: "arrow function with token parameter", input: "items.map(token => token.id)"},
	{name: "rust scope path after secret key", input: "secret::Manager::new()"},
	{name: "tokenizer assignment", input: `tokenizer = "cl100k_base"`},
	{name: "tokenize call", input: "tokenize(text)"},
	{name: "yaml block under vague key", input: "session_name: |\n  daily standup notes\nnext: 1"},
}

func TestTableHidesSecrets(t *testing.T) {
	assertRedactCases(t, tableHideCases)
}

func TestTableKeepsCodeAndNonSecrets(t *testing.T) {
	assertRedactCases(t, tableKeepCases)
}
