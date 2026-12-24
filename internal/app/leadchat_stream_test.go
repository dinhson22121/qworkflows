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
	streamUser        = "dev@example.com"
	streamProject     = "proj"
	streamYAMLSecret  = "hunter " + "two"
	streamPEMBody     = "MIIEpAIBAAKCAQEA0" + "synthetic"
	streamOptionValue = "corgi-" + "battery-staple"
	streamQuietWindow = 300 * time.Millisecond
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

func drainStream(live <-chan leadchatdomain.ChatEvent, initial []leadchatdomain.ChatEvent) []leadchatdomain.ChatEvent {
	events := append([]leadchatdomain.ChatEvent(nil), initial...)
	for {
		select {
		case ev, ok := <-live:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-time.After(streamQuietWindow):
			return events
		}
	}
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
	return leadchatapp.NewSessions(context.Background(), streamLauncher{proc: proc}, catalog, discardAudit{}, agentsdomain.Redact, newLeadID, time.Now)
}

func TestLeadStreamNeverShowsSecretsDeliveredInPieces(t *testing.T) {
	text := streamLeadText()
	for _, size := range []int{3, 7, 50} {
		t.Run(fmt.Sprintf("pieces of %d", size), func(t *testing.T) {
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
			defer sub.Cancel()

			proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcInit, SessionID: "cli-1"}
			for _, piece := range splitIntoPieces(text, size) {
				proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcTextDelta, Text: piece}
			}
			proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcResult}

			events := drainStream(sub.Live, sub.Replay)
			if got, want := joinedDeltas(events), agentsdomain.Redact(text); got != want {
				t.Fatalf("streamed text = %q, want %q", got, want)
			}
			for _, ev := range events {
				dump := fmt.Sprintf("%+v", ev)
				for _, secret := range []string{streamYAMLSecret, streamPEMBody, streamOptionValue} {
					if strings.Contains(dump, secret) {
						t.Fatalf("secret %q visible in event %s", secret, dump)
					}
				}
			}
		})
	}
}
