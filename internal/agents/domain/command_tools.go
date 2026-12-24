package domain

type commandTool struct {
	names         []string
	subcommand    string
	secretShort   string
	secretLong    []string
	valuedShort   string
	passwordAfter byte
	valuePrefix   string
	gluedOnly     bool
	optionsFirst  bool
}

var commandTools = []commandTool{
	{names: []string{"curl"}, secretShort: "uU", secretLong: []string{"--user", "--proxy-user"}, valuedShort: "dHXoFeAbcTmrwxEKCDPQtYyzh", passwordAfter: ':'},
	{names: []string{"docker", "podman", "helm", "az", "skopeo", "nerdctl", "buildah", "crane", "oras"}, subcommand: "login", secretShort: "p", secretLong: []string{"--password"}, valuedShort: "u"},
	{names: []string{"skopeo"}, secretLong: []string{"--creds", "--src-creds", "--dest-creds"}, passwordAfter: ':'},
	{names: []string{"redis-cli"}, secretShort: "a", secretLong: []string{"--pass"}, valuedShort: "hpnsurid"},
	{names: []string{"sshpass"}, secretShort: "p", valuedShort: "fdP", optionsFirst: true},
	{names: []string{"mysql", "mysqldump", "mysqladmin", "mariadb", "mariadb-dump", "mariadb-admin"}, secretShort: "p", valuedShort: "uhPSDe", gluedOnly: true},
	{names: []string{"mongosh", "mongo", "mongodump", "mongorestore", "mongoexport", "mongoimport"}, secretShort: "p", secretLong: []string{"--password"}, valuedShort: "uhd"},
	{names: []string{"ldapsearch", "ldapadd", "ldapmodify", "ldapdelete", "ldapwhoami"}, secretShort: "w", valuedShort: "bDhHpofSYsl"},
	{names: []string{"smbclient"}, secretShort: "U", secretLong: []string{"--user"}, valuedShort: "pIWmcdt", passwordAfter: '%'},
	{names: []string{"sqlcmd"}, secretShort: "P", valuedShort: "SUdqQio"},
	{names: []string{"plink", "pscp"}, secretLong: []string{"-pw"}},
	{names: []string{"zip", "unzip"}, secretShort: "P"},
	{names: []string{"openssl"}, secretLong: []string{"-passin", "-passout", "-pass"}, valuePrefix: "pass:"},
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
