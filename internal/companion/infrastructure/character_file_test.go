package infrastructure

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

func tinyGLB(magic, chunkType, json string) []byte {
	var out bytes.Buffer
	out.WriteString(magic)
	for _, value := range []uint32{2, uint32(20 + len(json)), uint32(len(json))} {
		_ = binary.Write(&out, binary.LittleEndian, value)
	}
	out.WriteString(chunkType)
	out.WriteString(json)
	return out.Bytes()
}

func writeCharacter(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "own.vrm")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const tinyMeta = `{"extensions":{"VRMC_vrm":{"meta":{"name":"Momo","authors":["ann"]}}}}`

func TestCharacterFilesInspectReadsTheMeta(t *testing.T) {
	path := writeCharacter(t, tinyGLB("glTF", "JSON", tinyMeta))

	file, err := CharacterFiles{}.Inspect(path)

	if err != nil || file.Version == "" || file.Character.Credit() != "Momo · ann" {
		t.Fatalf("Inspect() = %+v, %v", file, err)
	}
}

func TestCharacterFilesInspectHonoursAnUnnecessaryCredit(t *testing.T) {
	path := writeCharacter(t, tinyGLB("glTF", "JSON", `{"extensions":{"VRMC_vrm":{"meta":{"name":"Momo","creditNotation":"unnecessary"}}}}`))

	file, err := CharacterFiles{}.Inspect(path)

	if err != nil || file.Character.CreditRequired {
		t.Fatalf("Inspect() = %+v, %v", file, err)
	}
}

func TestCharacterFilesInspectRefuses(t *testing.T) {
	huge := writeCharacter(t, tinyGLB("glTF", "JSON", tinyMeta))
	if err := os.Truncate(huge, domain.MaxCharacterBytes+1); err != nil {
		t.Fatal(err)
	}
	longChunk := tinyGLB("glTF", "JSON", tinyMeta)
	binary.LittleEndian.PutUint32(longChunk[12:], 1<<30)
	tests := []struct{ name, path, want string }{
		{name: "missing", path: filepath.Join(t.TempDir(), "none.vrm"), want: "no such file"},
		{name: "directory", path: t.TempDir(), want: "regular file"},
		{name: "too large", path: huge, want: "100 MB"},
		{name: "not glTF", path: writeCharacter(t, tinyGLB("PNG!", "JSON", tinyMeta)), want: "not a binary glTF"},
		{name: "short", path: writeCharacter(t, []byte("glTF")), want: "not a binary glTF"},
		{name: "no JSON chunk", path: writeCharacter(t, tinyGLB("glTF", "BIN\x00", tinyMeta)), want: "not a binary glTF"},
		{name: "chunk longer than the file", path: writeCharacter(t, longChunk), want: "not a binary glTF"},
		{name: "broken JSON", path: writeCharacter(t, tinyGLB("glTF", "JSON", `{`)), want: "not a binary glTF"},
		{name: "no VRM 1.0", path: writeCharacter(t, tinyGLB("glTF", "JSON", `{"extensions":{"VRM":{}}}`)), want: "VRMC_vrm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CharacterFiles{}.Inspect(tt.path)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Inspect() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCharacterFilesOpenServesOnlyTheInspectedFile(t *testing.T) {
	data := tinyGLB("glTF", "JSON", tinyMeta)
	path := writeCharacter(t, data)
	file, err := CharacterFiles{}.Inspect(path)
	if err != nil {
		t.Fatal(err)
	}

	content, err := CharacterFiles{}.Open(path, file.Version)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(content.Data)
	_ = content.Data.Close()
	if err != nil || !bytes.Equal(got, data) || content.Modified.IsZero() {
		t.Fatalf("Open() read %d bytes, %v", len(got), err)
	}

	if err := os.WriteFile(path, append(data, 'x'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (CharacterFiles{}).Open(path, file.Version); err == nil {
		t.Fatal("Open() of a changed file = nil error")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := (CharacterFiles{}).Open(path, file.Version); err == nil {
		t.Fatal("Open() of a removed file = nil error")
	}
}
