package application

import (
	"errors"
	"io"
	"path/filepath"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type CharacterFile struct {
	Character domain.Character
	Version   string
}

type CharacterContent struct {
	Data     io.ReadSeekCloser
	Modified time.Time
}

type CharacterStore interface {
	Inspect(path string) (CharacterFile, error)
	Open(path, version string) (CharacterContent, error)
}

var ErrCharacterPathRelative = errors.New("the path is not absolute")

type OwnCharacter struct {
	store CharacterStore
	path  string
	file  CharacterFile
}

func LoadCharacter(store CharacterStore, path string) (*OwnCharacter, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrCharacterPathRelative
	}
	file, err := store.Inspect(path)
	if err != nil {
		return nil, err
	}
	return &OwnCharacter{store: store, path: path, file: file}, nil
}

func (c *OwnCharacter) Version() string { return c.file.Version }

func (c *OwnCharacter) Credit() string { return c.file.Character.Credit() }

func (c *OwnCharacter) Open() (CharacterContent, error) {
	return c.store.Open(c.path, c.file.Version)
}
