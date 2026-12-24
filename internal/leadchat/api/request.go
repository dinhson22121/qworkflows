package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	maxEscapedRuneBytes = 12
	jsonEnvelopeBytes   = 256
	maxBodyBytes        = application.MaxMessageRunes*maxEscapedRuneBytes + jsonEnvelopeBytes
	mediaJSON           = "application/json"
)

var (
	errNotObject     = errors.New("body is not a JSON object")
	errDuplicateKey  = errors.New("duplicate JSON key")
	errTrailingValue = errors.New("body has more than one JSON value")
)

func decodeJSON[T any](w http.ResponseWriter, r *http.Request, dst *T) bool {
	if !isJSONRequest(r) {
		writeError(w, http.StatusUnsupportedMediaType, codeUnsupportedMedia)
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeReadError(w, err)
		return false
	}
	if err := decodeSingleObject(raw, dst); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidJSON)
		return false
	}
	return true
}

func isJSONRequest(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get(headerContentType))
	return err == nil && mediaType == mediaJSON
}

func writeReadError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, codeBodyTooLarge)
		return
	}
	writeError(w, http.StatusBadRequest, codeInvalidJSON)
}

func decodeSingleObject(raw []byte, dst any) error {
	if err := rejectDuplicateKeys(raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errTrailingValue
	}
	return nil
}

func rejectDuplicateKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	if err != nil {
		return err
	}
	if open != json.Delim('{') {
		return errNotObject
	}
	seen := map[string]struct{}{}
	for dec.More() {
		key, err := objectKey(dec)
		if err != nil {
			return err
		}
		if _, dup := seen[key]; dup {
			return errDuplicateKey
		}
		seen[key] = struct{}{}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return err
		}
	}
	return nil
}

func objectKey(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	key, ok := tok.(string)
	if !ok {
		return "", errNotObject
	}
	return key, nil
}
