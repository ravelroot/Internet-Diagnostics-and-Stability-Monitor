package ui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	for address, want := range map[string]string{"/": "text/html; charset=utf-8", "/js/main.js": "text/javascript; charset=utf-8", "/css/estilo.css": "text/css; charset=utf-8", "/img/logo.svg": "image/svg+xml"} {
		if content, kind, ok := Load(address); !ok || kind != want || len(content) == 0 {
			t.Errorf("%s: %s %v", address, kind, ok)
		}
	}
	for _, address := range []string{"/../go.mod", "/ui.go", "/js", "/nada.js", "/fonts/OFL-InstrumentSans.txt"} {
		if _, _, ok := Load(address); ok {
			t.Errorf("%s não deveria ser servido", address)
		}
	}
}

func TestInterfaceStaysLocalAndSafe(t *testing.T) {
	unsafe := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function`)
	remote := regexp.MustCompile(`https?://[^\s"'` + "`" + `)]+`)
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(name, ".woff2") {
			return err
		}
		raw, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		if found := unsafe.Find(raw); found != nil {
			t.Errorf("%s usa %s", name, found)
		}
		for _, link := range remote.FindAllString(string(raw), -1) {
			if !strings.HasPrefix(link, "http://www.w3.org/") && link != "http://c2pa.org/manifest" {
				t.Errorf("%s aponta para %s", name, link)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
