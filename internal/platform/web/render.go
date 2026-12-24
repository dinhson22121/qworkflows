package web

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path"
)

const layoutFile = "layout.html"

type Renderer struct {
	pages     map[string]*template.Template
	fragments *template.Template
}

func NewRenderer(files fs.FS, funcs template.FuncMap) (*Renderer, error) {
	entries, err := fs.Glob(files, "*.html")
	if err != nil {
		return nil, err
	}
	partials, err := fs.Glob(files, "partials/*.html")
	if err != nil {
		return nil, err
	}
	var fragments *template.Template
	if len(partials) > 0 {
		fragments, err = template.New("fragments").Funcs(funcs).ParseFS(files, partials...)
		if err != nil {
			return nil, fmt.Errorf("parse partials: %w", err)
		}
	}
	r := &Renderer{pages: map[string]*template.Template{}, fragments: fragments}
	for _, entry := range entries {
		if entry == layoutFile {
			continue
		}
		patterns := append([]string{layoutFile, entry}, partials...)
		t, err := template.New(path.Base(entry)).Funcs(funcs).ParseFS(files, patterns...)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", entry, err)
		}
		r.pages[entry] = t
	}
	return r, nil
}

func (r *Renderer) RenderFragment(name string, data any) (template.HTML, error) {
	if r.fragments == nil {
		return "", fmt.Errorf("fragment %s not found", name)
	}
	var buf bytes.Buffer
	if err := r.fragments.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render fragment %s: %w", name, err)
	}
	return template.HTML(buf.String()), nil
}

func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data any) {
	t, ok := r.pages[page]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
