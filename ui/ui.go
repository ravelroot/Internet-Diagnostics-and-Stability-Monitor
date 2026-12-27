package ui

import (
	"embed"
	"path"
	"strings"
)

//go:embed index.html css js fonts/*.woff2 img
var files embed.FS

const Policy = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

var types = map[string]string{
	".html":  "text/html; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
}

func Load(address string) (content []byte, contentType string, found bool) {
	name := strings.TrimPrefix(path.Clean("/"+address), "/")
	if name == "" {
		name = "index.html"
	}
	contentType, known := types[path.Ext(name)]
	if !known {
		return nil, "", false
	}
	content, err := files.ReadFile(name)
	return content, contentType, err == nil
}
