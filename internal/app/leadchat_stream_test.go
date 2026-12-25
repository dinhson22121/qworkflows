package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	leadchatapp "github.com/dinhson22121/qworkflows/internal/leadchat/application"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	streamUser          = "dev@example.com"
	streamProject       = "proj"
	streamYAMLSecret    = "hunter " + "two"
	streamPEMBody       = "MIIEpAIBAAKCAQEA0" + "synthetic"
	streamOptionValue   = "corgi-" + "battery-staple"
	streamEndMarker     = "end-of-test-stream"
	streamCurlSecret    = "Curl" + "Pass" + "99x"
	streamDockerSecret  = "Docker" + "Pass" + "123456"
	streamSessionSecret = "Xk9fQ2mZr7Lp4Wd8"
	streamGoogleToken   = "ya29.a0AfH6SMB" + "xyzabcdefghijklmnop12345"
	streamURLPassword   = "p@ss" + "word" + "123"
)

type streamProcess struct {
	events chan leadchatapp.ProcessEvent
}

func (p *streamProcess) Send(string) error                                  { return nil }
func (p *streamProcess) Respond(string, bool, string, map[string]any) error { return nil }
func (p *streamProcess) Events() <-chan leadchatapp.ProcessEvent            { return p.events }
func (p *streamProcess) Close() error                                       { return nil }

type streamLauncher struct {
	proc *streamProcess
}

func (l streamLauncher) Start(context.Context, leadchatapp.StartSpec) (leadchatapp.Process, error) {
	return l.proc, nil
}

type discardAudit struct{}

func (discardAudit) Append(leadchatdomain.AuditEntry) error { return nil }

func (discardAudit) Recent(int) ([]leadchatdomain.AuditEntry, error) { return nil, nil }

func (discardAudit) RecentFor(string, int) ([]leadchatdomain.AuditEntry, bool, error) {
	return nil, false, nil
}

func streamLeadText() string {
	pem := "-----BEGIN " + "RSA PRIVATE KEY-----\n" + streamPEMBody + "\n-----END " + "RSA PRIVATE KEY-----"
	yaml := "Config:\npassword: |\n  " + streamYAMLSecret + "\n  more\nnext: ok\n"
	command := "run tool --password " + streamOptionValue + " now\n"
	return yaml + pem + "\n" + command + strings.Repeat("w ", 60) + "end"
}

func splitIntoPieces(text string, size int) []string {
	var pieces []string
	for start := 0; start < len(text); start += size {
		pieces = append(pieces, text[start:min(start+size, len(text))])
	}
	return pieces
}

func joinedDeltas(events []leadchatdomain.ChatEvent) string {
	var out strings.Builder
	for _, ev := range events {
		if ev.Kind == leadchatdomain.EventAssistantDelta {
			out.WriteString(ev.Text)
		}
	}
	return out.String()
}

func newStreamSessions(t *testing.T, proc *streamProcess) *leadchatapp.Sessions {
	t.Helper()
	dir := filepath.Join(t.TempDir(), streamProject)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	catalog, _ := leadchatdomain.NewCatalog([]string{dir})
	return leadchatapp.NewSessions(context.Background(), streamLauncher{proc: proc}, catalog, discardAudit{}, agentsdomain.Redact, commandLine{}, newLeadID, time.Now)
}

func streamedEvents(t *testing.T, text string, size int) []leadchatdomain.ChatEvent {
	t.Helper()
	return streamPieces(t, splitIntoPieces(text, size))
}

func streamPieces(t *testing.T, pieces []string) []leadchatdomain.ChatEvent {
	t.Helper()
	proc := &streamProcess{events: make(chan leadchatapp.ProcessEvent, 4096)}
	sessions := newStreamSessions(t, proc)
	info, err := leadchatapp.StartLead{Sessions: sessions}.Execute(context.Background(), streamUser, streamProject, "sonnet")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := leadchatapp.SubscribeLead{Sessions: sessions}.Execute(streamUser, info.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Cancel)
	proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcInit, SessionID: "cli-1"}
	for _, piece := range pieces {
		proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcTextDelta, Text: piece}
	}
	proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcResult}
	proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcWarning, Text: streamEndMarker}
	return eventsUntilEnd(t, sub.Replay, sub.Live)
}

func eventsUntilEnd(t *testing.T, replay []leadchatdomain.ChatEvent, live <-chan leadchatdomain.ChatEvent) []leadchatdomain.ChatEvent {
	t.Helper()
	events := append([]leadchatdomain.ChatEvent(nil), replay...)
	for ev := range live {
		events = append(events, ev)
		if ev.Kind == leadchatdomain.EventStatus && ev.Text == streamEndMarker {
			return events
		}
	}
	t.Fatalf("the subscription closed before the end of the stream, after %d events", len(events))
	return nil
}

func assertNoSecretInEvents(t *testing.T, events []leadchatdomain.ChatEvent, secrets []string) {
	t.Helper()
	for _, ev := range events {
		dump := fmt.Sprintf("%+v", ev)
		for _, secret := range secrets {
			if strings.Contains(dump, secret) {
				t.Fatalf("secret %q visible in event %s", secret, dump)
			}
		}
	}
}

func TestLeadStreamNeverShowsSecretsDeliveredInPieces(t *testing.T) {
	text := streamLeadText()
	for _, size := range []int{3, 7, 50} {
		t.Run(fmt.Sprintf("pieces of %d", size), func(t *testing.T) {
			events := streamedEvents(t, text, size)
			if got, want := joinedDeltas(events), agentsdomain.Redact(text); got != want {
				t.Fatalf("streamed text = %q, want %q", got, want)
			}
			assertNoSecretInEvents(t, events, []string{streamYAMLSecret, streamPEMBody, streamOptionValue})
		})
	}
}

func TestLeadStreamNeverShowsNewFormsDeliveredInPieces(t *testing.T) {
	text := streamNewFormsText()
	for _, size := range []int{3, 7, 50} {
		t.Run(fmt.Sprintf("pieces of %d", size), func(t *testing.T) {
			events := streamedEvents(t, text, size)
			if got, want := joinedDeltas(events), agentsdomain.Redact(text); got != want {
				t.Fatalf("streamed text = %q, want %q", got, want)
			}
			assertNoSecretInEvents(t, events, streamNewFormSecrets)
		})
	}
}

var streamNewFormSecrets = []string{
	streamCurlSecret,
	streamDockerSecret,
	streamSessionSecret,
	streamGoogleToken,
	streamURLPassword,
}

func streamNewFormsText() string {
	return "Run curl -u admin:" + streamCurlSecret + " https://api.example.com/v1 now.\n" +
		"docker login -p " + streamDockerSecret + " ghcr.io\n" +
		"session: " + streamSessionSecret + " ends\n" +
		"token is " + streamGoogleToken + " and " + "postgres://app:" + streamURLPassword + "@db.internal:5432/prod\n" +
		strings.Repeat("w ", 60) + "end"
}
