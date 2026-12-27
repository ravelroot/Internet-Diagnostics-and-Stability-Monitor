package remedy

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func powerShellOrSkip(t *testing.T) Shell {
	t.Helper()
	if windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil {
		t.Skip("sem PowerShell de verdade no Wine")
	}
	shell, err := NewShell()
	if err != nil {
		t.Fatal(err)
	}
	return shell
}

func TestScriptsParseInPowerShell(t *testing.T) {
	shell := powerShellOrSkip(t)
	scripts := map[string]string{}
	var err error
	for _, r := range Catalog() {
		if scripts[r.ID], err = r.apply(Context{InterfaceIndex: 12, PID: 900, Process: "steam"}); err != nil {
			t.Fatal(err)
		}
	}
	for id, data := range map[string]string{"fast-dns": `{"index":7,"servers":["9.9.9.9"]}`, "wifi-power": `{"ac":0,"dc":2}`, "limit-updates": `{"created":true}`} {
		r, err := Find(id)
		if err != nil {
			t.Fatal(err)
		}
		if scripts[id+"/undo"], err = r.undo(Context{}, data); err != nil {
			t.Fatal(err)
		}
	}
	for id, script := range scripts {
		quoted := "'" + strings.ReplaceAll(script, "'", "''") + "'"
		if _, err := (Runner{Shell: shell}).run(t.Context(), "[void][scriptblock]::Create("+quoted+")"); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestShellReportsFailuresAndAccents(t *testing.T) {
	shell := powerShellOrSkip(t)
	r := Runner{Shell: shell}
	if out, err := r.run(t.Context(), "'ok'"); err != nil || strings.TrimSpace(out) != "ok" {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := r.run(t.Context(), "throw 'falhou de propósito'"); err == nil || !strings.Contains(err.Error(), "propósito") {
		t.Fatalf("%v", err)
	}
}
