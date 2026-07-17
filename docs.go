package main

import (
	"embed"
	"net/http"
)

//go:embed openapi.yaml docs/index.html
var docsFS embed.FS

func registerDocsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/docs", serveDocsIndex)
	mux.HandleFunc("/docs/", serveDocsIndex)
	mux.HandleFunc("/openapi.yaml", serveOpenAPISpec)
}

func serveDocsIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if r.URL.Path != "/docs" && r.URL.Path != "/docs/" {
		writeError(w, notFound("route introuvable"))
		return
	}
	body, err := docsFS.ReadFile("docs/index.html")
	if err != nil {
		writeError(w, notFound("documentation introuvable"))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func serveOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/openapi.yaml" {
		writeError(w, notFound("route introuvable"))
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	body, err := docsFS.ReadFile("openapi.yaml")
	if err != nil {
		writeError(w, notFound("spécification introuvable"))
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
