package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

const (
	artPathPrefix   = "/static/art/"
	artCacheControl = "public, max-age=604800"
)

//go:embed assets/templates assets/static
var assets embed.FS

func StaticHandler() http.Handler {
	sub, err := fs.Sub(assets, "assets/static")
	if err != nil {
		panic(err)
	}
	files := http.StripPrefix("/static/", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, artPathPrefix) {
			w.Header().Set("Cache-Control", artCacheControl)
		}
		files.ServeHTTP(w, r)
	})
}

func TemplateFS() fs.FS {
	sub, err := fs.Sub(assets, "assets/templates")
	if err != nil {
		panic(err)
	}
	return sub
}

func FaviconHandler() http.HandlerFunc {
	icon, err := assets.ReadFile("assets/static/favicon.svg")
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(icon)
	}
}
