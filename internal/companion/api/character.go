package api

import (
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
)

const (
	CharacterPath         = "/companion/character.vrm"
	characterWriteTimeout = 10 * time.Minute
)

func RegisterCharacter(mux *http.ServeMux, character *application.OwnCharacter) {
	if character == nil {
		return
	}
	mux.HandleFunc("GET "+CharacterPath, func(w http.ResponseWriter, r *http.Request) {
		content, err := character.Open()
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		defer content.Data.Close()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(characterWriteTimeout))
		h := w.Header()
		h.Set("Content-Type", "model/gltf-binary")
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
		h.Set("ETag", `"`+character.Version()+`"`)
		http.ServeContent(w, r, "", content.Modified, content.Data)
	})
}
