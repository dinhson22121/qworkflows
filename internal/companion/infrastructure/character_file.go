package infrastructure

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const (
	glbHeaderBytes   = 20
	maxJSONChunk     = 16 << 20
	versionHexLength = 16
)

var (
	errNotGLB         = errors.New("not a binary glTF file")
	errNotRegular     = errors.New("not a regular file")
	errTooLarge       = errors.New("larger than 100 MB")
	errNotVRM         = errors.New("no VRMC_vrm extension, a VRM 1.0 file is needed")
	errCharacterMoved = errors.New("the file changed since the start")
	creditNotRequired = "unnecessary"
)

type CharacterFiles struct{}

type vrmDocument struct {
	Extensions struct {
		VRM *struct {
			Meta struct {
				Name           string   `json:"name"`
				Authors        []string `json:"authors"`
				CreditNotation string   `json:"creditNotation"`
			} `json:"meta"`
		} `json:"VRMC_vrm"`
	} `json:"extensions"`
}

func (CharacterFiles) Inspect(path string) (application.CharacterFile, error) {
	file, info, err := openRegular(path)
	if err != nil {
		return application.CharacterFile{}, err
	}
	defer file.Close()
	character, err := readCharacter(file, info.Size())
	if err != nil {
		return application.CharacterFile{}, err
	}
	return application.CharacterFile{Character: character, Version: versionOf(info)}, nil
}

func (CharacterFiles) Open(path, version string) (application.CharacterContent, error) {
	file, info, err := openRegular(path)
	if err != nil {
		return application.CharacterContent{}, err
	}
	if versionOf(info) != version {
		_ = file.Close()
		return application.CharacterContent{}, errCharacterMoved
	}
	return application.CharacterContent{Data: file, Modified: info.ModTime()}, nil
}

func openRegular(path string) (*os.File, os.FileInfo, error) {
	before, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, nil, errNotRegular
	}
	if before.Size() > domain.MaxCharacterBytes {
		return nil, nil, errTooLarge
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !os.SameFile(before, info) {
		_ = file.Close()
		return nil, nil, errCharacterMoved
	}
	return file, info, nil
}

func versionOf(info os.FileInfo) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d:%d", info.Size(), info.ModTime().UnixNano()))
	return hex.EncodeToString(sum[:])[:versionHexLength]
}

func readCharacter(r io.Reader, size int64) (domain.Character, error) {
	header := make([]byte, glbHeaderBytes)
	if _, err := io.ReadFull(r, header); err != nil {
		return domain.Character{}, errNotGLB
	}
	length := int64(binary.LittleEndian.Uint32(header[12:]))
	if string(header[:4]) != "glTF" || string(header[16:]) != "JSON" || length > maxJSONChunk || length > size-glbHeaderBytes {
		return domain.Character{}, errNotGLB
	}
	chunk := make([]byte, length)
	if _, err := io.ReadFull(r, chunk); err != nil {
		return domain.Character{}, errNotGLB
	}
	var document vrmDocument
	if err := json.Unmarshal(chunk, &document); err != nil {
		return domain.Character{}, errNotGLB
	}
	if document.Extensions.VRM == nil {
		return domain.Character{}, errNotVRM
	}
	meta := document.Extensions.VRM.Meta
	return domain.Character{Name: meta.Name, Authors: meta.Authors, CreditRequired: meta.CreditNotation != creditNotRequired}, nil
}
