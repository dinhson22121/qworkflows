package domain

type commandTool struct {
	names        []string
	subcommand   string
	secretShort  string
	secretLong   []string
	valuedShort  string
	userPassword bool
	gluedOnly    bool
	optionsFirst bool
}

var commandTools = []commandTool{
	{names: []string{"curl"}, secretShort: "uU", secretLong: []string{"--user", "--proxy-user"}, valuedShort: "dHXoFeAbcTmrwxEKCDPQtYyzh", userPassword: true},
	{names: []string{"docker", "podman", "helm", "az", "skopeo"}, subcommand: "login", secretShort: "p", secretLong: []string{"--password"}, valuedShort: "u"},
	{names: []string{"redis-cli"}, secretShort: "a", secretLong: []string{"--pass"}, valuedShort: "hpnsurid"},
	{names: []string{"sshpass"}, secretShort: "p", valuedShort: "fdP", optionsFirst: true},
	{names: []string{"mysql", "mysqldump", "mysqladmin"}, secretShort: "p", valuedShort: "uhPSDe", gluedOnly: true},
}

func (t *commandTool) named(word []byte) bool {
	start := len(word)
	for start > 0 && isNameByte(word[start-1]) {
		start--
	}
	word = word[start:]
	for _, name := range t.names {
		if string(word) == name {
			return true
		}
	}
	return false
}
