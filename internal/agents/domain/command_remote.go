package domain

import "slices"

var (
	containerTools   = []string{"docker", "podman", "nerdctl", "docker-compose", "kubectl", "oc"}
	containerVerbs   = []string{"exec", "run"}
	sshValuedOptions = []string{"-p", "-i", "-l", "-o", "-L", "-R", "-J", "-F", "-b", "-c"}
)

func startsRemoteCommand(nearestFirst []string) bool {
	at := slices.IndexFunc(nearestFirst, func(word string) bool {
		name := commandName(word)
		return name == "ssh" || slices.Contains(containerTools, name)
	})
	if at < 0 || slices.ContainsFunc(nearestFirst[at+1:], isOrdinary) {
		return false
	}
	nearer := slices.Clone(nearestFirst[:at])
	slices.Reverse(nearer)
	if commandName(nearestFirst[at]) == "ssh" {
		return isSSHHostOnly(nearer)
	}
	return reachesContainerTarget(nearer)
}

func isSSHHostOnly(words []string) bool {
	hosts := 0
	for i := 0; i < len(words); i++ {
		switch {
		case slices.Contains(sshValuedOptions, words[i]):
			i++
		case !isOption(words[i]):
			hosts++
		}
	}
	return hosts == 1
}

func reachesContainerTarget(words []string) bool {
	verb := slices.IndexFunc(words, func(word string) bool { return slices.Contains(containerVerbs, word) })
	if verb < 0 || verb == len(words)-1 || isOption(words[len(words)-1]) {
		return false
	}
	rest := words[verb+1:]
	targets := 0
	for i, word := range rest {
		if isOrdinary(word) {
			return false
		}
		if !isOption(word) && (i == 0 || !takesValue(rest[i-1])) {
			targets++
		}
	}
	return targets <= 1
}
