package shell

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

var opened struct {
	method string
	err    error
}

func TestMain(m *testing.M) {
	if os.Getenv("SISMO_TESTE_REAL") != "" {
		limit := time.AfterFunc(90*time.Second, func() { panic("a interface não carregou") })
		opened.method, opened.err = openAndClose()
		limit.Stop()
	}
	os.Exit(m.Run())
}

func openAndClose() (string, error) {
	dir, err := os.MkdirTemp("", "sismo-janela-")
	if err != nil {
		return "", err
	}
	first := ""
	var failure error
	var w *Window
	w, err = New(Options{DataDir: dir, ConfirmClose: func(uintptr) bool { return true }, OnFailure: func(err error) { failure = errors.Join(failure, err) },
		OnMessage: func(message string) {
			var request struct{ Method string }
			failure = errors.Join(failure, json.Unmarshal([]byte(message), &request))
			first = request.Method
			w.Close()
		}})
	if err != nil {
		return "", err
	}
	w.Run()
	return first, failure
}

func TestRealWindowLoadsTheInterface(t *testing.T) {
	if os.Getenv("SISMO_TESTE_REAL") == "" {
		t.Skip("defina SISMO_TESTE_REAL=1 num Windows de verdade")
	}
	if opened.err != nil || opened.method != "boot" {
		t.Fatalf("primeira mensagem da interface: %q, erro: %v", opened.method, opened.err)
	}
}

func TestSameOrigin(t *testing.T) {
	cases := map[string]bool{
		"https://sismo.localhost/":             true,
		"https://sismo.localhost/js/main.js":   true,
		"http://sismo.localhost/":              false,
		"https://sismo.localhost.example.com/": false,
		"https://example.com/sismo.localhost":  false,
		"https://sismo.localhost@example.com/": false,
		"about:blank":                          false,
	}
	for address, want := range cases {
		if got := sameOrigin(address); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}
