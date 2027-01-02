package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const (
	maxBodyBytes = 64 << 10
	mediaJSON    = "application/json"
)

type messageRequest struct {
	Text string `json:"text"`
}

type keyRequest struct {
	Key      string `json:"key"`
	Question string `json:"question"`
}

var errTrailingValue = errors.New("body has more than one JSON value")

func decodeJSON[T any](w http.ResponseWriter, r *http.Request, dst *T) bool {
	if !isJSONRequest(r) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return false
	}
	if err := decodeSingleObject(raw, dst); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return false
	}
	return true
}

func isJSONRequest(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get(headerContentType))
	return err == nil && mediaType == mediaJSON
}

func decodeSingleObject(raw []byte, dst any) error {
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
