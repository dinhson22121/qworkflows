package application

import (
	"errors"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type fakeCharacterStore struct {
	err    error
	opened *string
}

func (f fakeCharacterStore) Inspect(string) (CharacterFile, error) {
	return CharacterFile{Character: domain.Character{Name: "Momo", CreditRequired: true}, Version: "v1"}, f.err
}

func (f fakeCharacterStore) Open(path, version string) (CharacterContent, error) {
	*f.opened = path + " " + version
	return CharacterContent{}, nil
}

func TestLoadCharacterRefusesARelativePath(t *testing.T) {
	if _, err := LoadCharacter(fakeCharacterStore{}, "own.vrm"); !errors.Is(err, ErrCharacterPathRelative) {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadCharacterPassesOnAnInspectionError(t *testing.T) {
	broken := errors.New("broken")
	if _, err := LoadCharacter(fakeCharacterStore{err: broken}, "/own.vrm"); !errors.Is(err, broken) {
		t.Fatalf("error = %v", err)
	}
}

func TestOwnCharacterOpensTheConfiguredFileOnly(t *testing.T) {
	var opened string
	character, err := LoadCharacter(fakeCharacterStore{opened: &opened}, "/own.vrm")
	if err != nil {
		t.Fatal(err)
	}

	_, err = character.Open()

	if err != nil || opened != "/own.vrm v1" || character.Credit() != "Momo" || character.Version() != "v1" {
		t.Fatalf("opened %q credit %q: %v", opened, character.Credit(), err)
	}
}
