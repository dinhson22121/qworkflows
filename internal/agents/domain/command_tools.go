package domain

import (
	"bytes"
	"strings"
	"unicode"
)

type commandTool struct {
	names         []string
	subcommand    string
	secretShort   string
	secretLong    []string
	valuedShort   string
	flags         string
	longWords     []string
	verbs         []string
	passwordAfter byte
	valuePrefix   string
	gluedOnly     bool
	optionsFirst  bool
	proseValue    func(option string, value []byte) bool
}

const minProsePasswordBytes = 6

func isNameAndPassword(option string, value []byte) bool {
	at := bytes.IndexByte(value, ':')
	return (option == "-u" || option == "--user") && at > 0 && at < len(value)-1
}

func isStrongGluedPassword(option string, value []byte) bool {
	return strings.HasPrefix(option, "-p") && len(value) >= minProsePasswordBytes &&
		bytes.ContainsAny(value, "0123456789") && bytes.IndexFunc(value, unicode.IsLetter) >= 0
}

var commandTools = []commandTool{
	{names: []string{"curl"}, secretShort: "uU", secretLong: []string{"--user", "--proxy-user"}, valuedShort: "dHXoFeAbcTmrwxEKCDPQtYyzh", passwordAfter: ':', flags: "sSkfLvigGINnqOJRlaBjpVZ#46012", proseValue: isNameAndPassword},
	{names: []string{"docker", "podman", "helm", "az", "skopeo", "nerdctl", "buildah", "crane", "oras"}, subcommand: "login", secretShort: "p", secretLong: []string{"--password"}, valuedShort: "u", verbs: []string{"login", "auth", "registry", "acr"}},
	{names: []string{"skopeo"}, secretLong: []string{"--creds", "--src-creds", "--dest-creds"}, passwordAfter: ':', verbs: []string{"copy", "inspect", "delete", "sync", "list-tags"}},
	{names: []string{"redis-cli"}, secretShort: "a", secretLong: []string{"--pass"}, valuedShort: "hpnsurid"},
	{names: []string{"sshpass"}, secretShort: "p", valuedShort: "fdP", flags: "ve", optionsFirst: true},
	{names: []string{"mysql", "mysqldump", "mysqladmin", "mariadb", "mariadb-dump", "mariadb-admin"}, secretShort: "p", valuedShort: "uhPSDe", flags: "BNsvfqCrtEAbLnX", gluedOnly: true, proseValue: isStrongGluedPassword},
	{names: []string{"mongosh", "mongo", "mongodump", "mongorestore", "mongoexport", "mongoimport"}, secretShort: "p", secretLong: []string{"--password", "-password"}, valuedShort: "uhd", longWords: []string{"-port", "-pretty"}},
	{names: []string{"ldapsearch", "ldapadd", "ldapmodify", "ldapdelete", "ldapwhoami"}, secretShort: "w", valuedShort: "bDhHpofSYsl", flags: "xvnkLMZWcrt"},
	{names: []string{"smbclient"}, secretShort: "U", secretLong: []string{"--user"}, valuedShort: "pIWmcdt", flags: "NEkq", passwordAfter: '%'},
	{names: []string{"sqlcmd"}, secretShort: "P", valuedShort: "SUdqQio", flags: "beCrmIXN"},
	{names: []string{"plink", "pscp"}, secretLong: []string{"-pw"}},
	{names: []string{"zip", "unzip"}, secretShort: "P", flags: "rqvjyoD0123456789"},
	{names: []string{"openssl"}, secretLong: []string{"-passin", "-passout", "-pass"}, valuePrefix: "pass:", verbs: []string{"pkcs12", "pkcs8", "pkcs7", "rsa", "ec", "req", "enc", "x509", "genrsa", "genpkey", "pkey"}},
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
