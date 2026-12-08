package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed pages/*
var files embed.FS

func Assets() http.Handler {
	pages, err := fs.Sub(files, "pages")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServerFS(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		local := path.Clean(req.URL.Path)
		if local == "/" {
			local = "/index.html"
		}
		if req.URL.Path != "/" && req.URL.Path != local {
			http.NotFound(w, req)
			return
		}
		info, err := fs.Stat(pages, strings.TrimPrefix(local, "/"))
		if err != nil || info.IsDir() {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'self'; form-action 'self'")
		fileServer.ServeHTTP(w, req)
	})
}
