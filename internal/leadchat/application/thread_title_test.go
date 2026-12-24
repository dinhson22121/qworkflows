package application

import (
	"strings"
	"testing"

	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestThreadTitleIsOneLineAndCutToLimit(t *testing.T) {
	got := threadTitle("Review\n  progress on   QES-142", nil)
	if got != "Review progress on QES-142" {
		t.Fatalf("title = %q", got)
	}
	long := threadTitle(strings.Repeat("ä", maxTitleRunes+10), nil)
	if len([]rune(long)) != maxTitleRunes+1 || !strings.HasSuffix(long, "…") {
		t.Fatalf("long title not cut to %d runes plus ellipsis: %d runes", maxTitleRunes, len([]rune(long)))
	}
}

func TestThreadTitleRedactsBeforeFlatteningAcrossLines(t *testing.T) {
	pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEAu1SU1LfVLPHCozMxH2Mo4lgOEePzNm0tRgeLezV6ffAt0gun\nVTLw7onLRnrq0/IzW7yWR7QkrmBL7jTKEn5u+qKhbwKfBstIs+bMY2Zkp18gnTxKLxoS\n-----END RSA PRIVATE KEY-----"
	title := threadTitle("Check this key:\n"+pem+"\nthen report", agentsdomain.Redact)
	if strings.Contains(title, "MIIE") || strings.Contains(title, "BEGIN") {
		t.Fatalf("key material shown in title: %q", title)
	}
	if title != "Check this key: [REDACTED] then report" {
		t.Fatalf("title = %q", title)
	}
}

func TestThreadTitleRedactsTokenOnSecondLine(t *testing.T) {
	token := "ghp_" + strings.Repeat("A1b2", 6)
	title := threadTitle("Deploy with\nAuthorization: Bearer "+token, agentsdomain.Redact)
	if strings.Contains(title, token) {
		t.Fatalf("token shown in title: %q", title)
	}
}

func TestThreadTitleDoesNotLeakSecretStraddlingTheCut(t *testing.T) {
	token := "sk-" + strings.Repeat("Z9x", 8)
	text := strings.Repeat("a", maxTitleRunes-5) + " " + token + " tail"
	title := threadTitle(text, agentsdomain.Redact)
	if strings.Contains(title, token[:10]) || strings.Contains(title, "Z9x") {
		t.Fatalf("secret fragment shown in title: %q", title)
	}
}

func TestThreadTitleFallsBackWhenOnlySecretRemains(t *testing.T) {
	if got := threadTitle("-----BEGIN PRIVATE KEY-----\nMIIEvQ==\n-----END PRIVATE KEY-----", agentsdomain.Redact); got != "" {
		t.Fatalf("title = %q, want empty fallback", got)
	}
}
