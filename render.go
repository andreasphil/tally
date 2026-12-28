package main

import (
	"bytes"
	"embed"
	"html/template"
	"log"
	"net/http"
)

//go:embed templates static
var static embed.FS

var shared = template.Must(template.ParseFS(static, "templates/shared/*.html", "templates/icons/*.svg"))

type page struct {
	Title string
	Data  any
}

func compileTemplate(name string) *template.Template {
	t := template.Must(template.Must(shared.Clone()).ParseFS(static, "templates/"+name))
	return t.Lookup(name)
}

func render(w http.ResponseWriter, t *template.Template, p page) {
	var buf bytes.Buffer

	if err := t.Execute(&buf, p); err != nil {
		log.Printf("failed to render %s: %v", t.Name(), err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	buf.WriteTo(w)
}
