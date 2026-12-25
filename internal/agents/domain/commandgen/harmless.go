package commandgen

import (
	"math/rand"
	"strings"
)

var (
	harmlessNames    = []string{"curl", "docker", "podman", "helm", "az", "skopeo", "nerdctl", "buildah", "crane", "oras", "redis-cli", "sshpass", "mysql", "mysqldump", "mariadb", "mongo", "mongosh", "mongodump", "ldapsearch", "smbclient", "sqlcmd", "plink", "pscp", "zip", "unzip", "openssl"}
	harmlessPaths    = []string{"%n", "/var/lib/%n", "./internal/%n", "/usr/bin/%n", `"%n"`, "'/etc/%n'", "pkg/%n/conf.d"}
	harmlessPrefixes = []string{"", "", "sudo ", "time ", "cd /tmp && ", "$ ", "Run this: ", "env A=1 ", "ls\n"}
	harmlessSuffixes = []string{"", " | sh", " && ls", "\nfind . -name %n -print", "; git log -p %n"}
	harmlessCommands = []string{
		"find %p -type f -print", "find . -name %n -print", "find %p -maxdepth 1 -perm 600", "go test %p -parallel 4",
		"go test %p -v -cpuprofile=cpu.out", "go build -o %p -p 4", "npm install %n -D", "npm run %n -port 80",
		"git log -p %n", "git diff %p -port", "git add %p -p", "tar -czf %n.tgz %p -P", "tar -xf a.tar %p -p",
		"ls -la %p -a", "ls %n -port", "ssh -p 2222 host ls %p -print", "ssh -i ~/.ssh/%n -p 22 host",
		"rsync -av -P %p host:/srv/%n", "rsync -a %n -port", "kubectl logs %n -p", "kubectl get pod %n -port -parallel",
		"grep -r %n -print %p", "find %p -user %n -print",
		"ssh host ls %p -print", "ssh user@host find %p -name %n -print", "docker exec db ls %p -port", "docker exec -it db find . -name %n -print",
		"docker compose exec app go test %p -parallel 4", "kubectl exec pod -- ls %p -p", "kubectl exec -it pod -- grep %n -port %p", "docker run --rm img find %p -user %n -print",
	}
)

func Harmless(rng *rand.Rand) string {
	name := pick(rng, harmlessNames)
	fill := func(text string) string {
		return strings.ReplaceAll(strings.ReplaceAll(text, "%p", pick(rng, harmlessPaths)), "%n", name)
	}
	command := fill(pick(rng, harmlessCommands))
	switch rng.Intn(4) {
	case 0:
		return wrapCommand(rng, fill(pick(rng, harmlessPrefixes[:8]))+command+fill(pick(rng, harmlessSuffixes)), "json")
	case 1:
		if !strings.ContainsAny(command, `"'`) {
			return pick(rng, []string{"", "CMD ", "command: "}) + "[" + joinList(rng, strings.Fields(command), pick(rng, []string{`"`, "'"})) + "]"
		}
	}
	return fill(pick(rng, harmlessPrefixes)) + command + fill(pick(rng, harmlessSuffixes))
}
