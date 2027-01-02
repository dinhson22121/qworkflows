package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	AccessView  Access = "view"
	AccessWrite Access = "write"

	KindWindows Kind = "windows"
	KindIPhone  Kind = "iphone"
	KindOther   Kind = "other"

	MaxDeviceNameRunes = 40
)

var (
	ErrDeviceNotFound   = errors.New("device not found")
	ErrDeviceNotAllowed = errors.New("device is not allowed")
	ErrInvalidName      = errors.New("device name must be 1 to 40 letters, digits, spaces, dots, dashes or underscores")
	ErrInvalidAccess    = errors.New("access must be view or write")
	ErrInvalidKind      = errors.New("kind must be windows, iphone or other")

	namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]*$`)
)

type Access string

type Kind string

type Device struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Access      Access    `json:"access"`
	Fingerprint string    `json:"fingerprint"`
	Added       time.Time `json:"added"`
	Expires     time.Time `json:"expires"`
	LastSeen    time.Time `json:"lastSeen"`
	LastAddr    string    `json:"lastAddr"`
}

func (d Device) CanWrite() bool {
	return d.Access == AccessWrite
}

func (d Device) ActiveAt(now time.Time) bool {
	return now.Before(d.Expires)
}

func ValidateDeviceName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if utf8.RuneCountInString(trimmed) < 1 || utf8.RuneCountInString(trimmed) > MaxDeviceNameRunes || !namePattern.MatchString(trimmed) {
		return "", ErrInvalidName
	}
	return trimmed, nil
}

func ParseAccess(raw string) (Access, error) {
	switch Access(raw) {
	case AccessView, AccessWrite:
		return Access(raw), nil
	default:
		return "", ErrInvalidAccess
	}
}

func ParseKind(raw string) (Kind, error) {
	switch Kind(raw) {
	case KindWindows, KindIPhone, KindOther:
		return Kind(raw), nil
	default:
		return "", ErrInvalidKind
	}
}

type File struct {
	Name    string
	Content []byte
}

type Download struct {
	Files       []File
	Password    string
	Fingerprint string
}

func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}
