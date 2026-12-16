//go:build unix

package infrastructure

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const lineHost = `{"n":"host"}`

func TestSandboxWatchersIgnoreLinksAndPipes(t *testing.T) {
	outside := t.TempDir()
	writeFixture(t, filepath.Join(outside, "session-9.jsonl"), lineHost+"\n")
	dir := t.TempDir()
	project := filepath.Join(dir, "one", "-work-app")
	writeFixture(t, filepath.Join(project, "a.jsonl"), lineOne+"\n")
	for link, target := range map[string]string{
		filepath.Join(project, "b.jsonl"):    filepath.Join(outside, "session-9.jsonl"),
		filepath.Join(dir, "one", "-linked"): outside,
		filepath.Join(dir, "linked-sandbox"): outside,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(project, "c.jsonl"), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := startSandboxes(t, dir)

	waitFor(t, "skipped pipe and link", func() bool {
		lines := rec.logLines()
		return hasTranscriptLine(rec.snapshot(), lineOne) && logContains(lines, "b.jsonl") && logContains(lines, "c.jsonl")
	})
	assertNoTranscriptLine(t, rec.snapshot(), lineHost)
}
