package domain

import "testing"

var cliFormPassword = "Cont" + "Pass" + "42x"

var cliFormHideCases = []redactCase{
	{name: "curl line continuation before user", input: "curl \\\n  -u admin:" + cliFormPassword + " \\\n  https://x", want: "curl \\\n  -u admin:" + RedactedMarker + " \\\n  https://x"},
	{name: "curl line continuation with equals user", input: "curl \\\r\n  --user=admin:" + cliFormPassword + " https://x", want: "curl \\\r\n  --user=admin:" + RedactedMarker + " https://x"},
	{name: "redis cli line continuation before auth", input: "redis-cli \\\n  -a " + cliFormPassword + " ping", want: "redis-cli \\\n  -a " + RedactedMarker + " ping"},
	{name: "sshpass line continuation before password", input: "sshpass \\\n  -p " + cliFormPassword + " ssh host", want: "sshpass \\\n  -p " + RedactedMarker + " ssh host"},
	{name: "command inside json with escaped quotes", input: `{"command":"curl -u \"admin:` + cliFormPassword + `\" x"}`, want: `{"command":"curl -u \"admin:` + RedactedMarker + `\" x"}`},
	{name: "combined short options ending in u", input: "curl -su admin:" + cliFormPassword + " https://x", want: "curl -su admin:" + RedactedMarker + " https://x"},
	{name: "combined short options with glued user", input: "curl -sSuadmin:" + cliFormPassword + " https://x", want: "curl -sSuadmin:" + RedactedMarker + " https://x"},
	{name: "helm registry login password", input: "helm registry login -u dev -p " + cliFormPassword + " ghcr.io", want: "helm registry login -u dev -p " + RedactedMarker + " ghcr.io"},
	{name: "az login password", input: "az login -p " + cliFormPassword, want: "az login -p " + RedactedMarker},
	{name: "docker login long password option", input: "docker login --password " + cliFormPassword + " ghcr.io", want: "docker login --password " + RedactedMarker + " ghcr.io"},
	{name: "redis cli long pass option", input: "redis-cli --pass " + cliFormPassword + " ping", want: "redis-cli --pass " + RedactedMarker + " ping"},
	{name: "call expression with secret string argument", input: "const token = getToken('" + cliFormPassword + "')", want: "const token = " + RedactedMarker},
}

var cliFormKeepCases = []redactCase{
	{name: "mkdir parents flag", input: "mkdir -p dir"},
	{name: "ssh port flag", input: "ssh -p 2222 host"},
	{name: "docker run publish flag", input: "docker run -p 8080:80 nginx"},
	{name: "git log patch flag", input: "git log -p main"},
	{name: "cp archive flag", input: "cp -a src dst"},
	{name: "curl user without password", input: "curl -u user https://x"},
	{name: "mysql user then database", input: "mysql -u root -p mydb"},
	{name: "prose login with p flag", input: "the login page -p flag"},
	{name: "destructuring with set state call", input: "const [password, setPassword] = useState('')"},
}

func TestCLIFormsAreHiddenAndOrdinaryCommandsKept(t *testing.T) {
	assertRedactCases(t, cliFormHideCases)
	assertRedactCases(t, cliFormKeepCases)
}
