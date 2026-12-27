package remedy

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeShell struct {
	output  string
	err     error
	scripts []string
}

func (f *fakeShell) Run(_ context.Context, script string) (string, error) {
	f.scripts = append(f.scripts, script)
	return f.output, f.err
}

func TestEveryRemedyIsDescribedAndBuilds(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Catalog() {
		if seen[r.ID] || r.Title == "" || r.What == "" || r.When == "" || r.apply == nil {
			t.Errorf("correção incompleta ou repetida: %+v", r)
		}
		seen[r.ID] = true
		if r.Undoable != (r.undo != nil) {
			t.Errorf("%s: desfazer inconsistente", r.ID)
		}
		script, err := r.apply(Context{InterfaceIndex: 12, PID: 900, Process: "steam"})
		if err != nil || script == "" || strings.Contains(script, "%!") {
			t.Errorf("%s: %q %v", r.ID, script, err)
		}
		if strings.Count(script, "{") != strings.Count(script, "}") || strings.Count(script, "(") != strings.Count(script, ")") {
			t.Errorf("%s: blocos desbalanceados", r.ID)
		}
	}
}

func TestInjectionIsRejected(t *testing.T) {
	r := Runner{Shell: &fakeShell{}, Elevated: true}
	for _, name := range []string{"a'; Remove-Item C:\\", "$(calc)", "a|b", "", "a\nb", "a’b", strings.Repeat("x", 200)} {
		if _, err := r.Apply(t.Context(), "close-app", Context{PID: 900, Process: name}); !errors.Is(err, ErrInvalidTarget) {
			t.Errorf("aceitou %q: %v", name, err)
		}
	}
	for _, data := range []string{`{"index":3,"servers":["1.1.1.1'; calc"]}`, `{"index":3,"servers":["fe80::1%eth0"]}`, `{"index":0}`, `não é json`} {
		if err := r.Undo(t.Context(), "fast-dns", Context{}, data); err == nil {
			t.Errorf("aceitou %s", data)
		}
	}
	if err := r.Undo(t.Context(), "wifi-power", Context{}, `{"ac":"0; calc","dc":1}`); err == nil {
		t.Error("aceitou texto no lugar de número")
	}
}

func TestAdminIsRequired(t *testing.T) {
	shell := &fakeShell{}
	r := Runner{Shell: shell}
	if _, err := r.Apply(t.Context(), "restart-adapter", Context{InterfaceIndex: 3}); !errors.Is(err, ErrNeedsAdmin) {
		t.Fatalf("%v", err)
	}
	if _, err := r.Apply(t.Context(), "flush-dns", Context{}); err != nil {
		t.Fatalf("%v", err)
	}
	if len(shell.scripts) != 1 {
		t.Fatalf("%d execuções", len(shell.scripts))
	}
	if _, err := r.Apply(t.Context(), "inexistente", Context{}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("%v", err)
	}
}

func TestUndoRestoresThePreviousState(t *testing.T) {
	shell := &fakeShell{output: `{"index":7,"servers":["192.168.0.10","9.9.9.9"]}` + "\r\n"}
	r := Runner{Shell: shell, Elevated: true}
	result, err := r.Apply(t.Context(), "fast-dns", Context{InterfaceIndex: 7})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Undo(t.Context(), "fast-dns", Context{}, result.UndoData); err != nil {
		t.Fatal(err)
	}
	if last := shell.scripts[1]; !strings.Contains(last, "@('192.168.0.10','9.9.9.9')") {
		t.Fatalf("roteiro: %s", last)
	}
	shell.output = `{"index":7,"servers":[]}`
	result, _ = r.Apply(t.Context(), "fast-dns", Context{InterfaceIndex: 7})
	if err := r.Undo(t.Context(), "fast-dns", Context{}, result.UndoData); err != nil || !strings.Contains(shell.scripts[3], "-ResetServerAddresses") {
		t.Fatalf("%v %s", err, shell.scripts[3])
	}
}

func TestUpdatesUndoRemovesOnlyWhatWasCreated(t *testing.T) {
	script, err := undoUpdates(Context{}, `{"created":false,"mode":1,"limit":null}`)
	if err != nil || !strings.Contains(script, "DODownloadMode 1 ") || !strings.Contains(script, "Remove-ItemProperty $k DOPercentage") || strings.Contains(script, "Remove-Item $k }") {
		t.Fatalf("%s %v", script, err)
	}
}

func TestMissingAdapter(t *testing.T) {
	r := Runner{Shell: &fakeShell{}, Elevated: true}
	if _, err := r.Apply(t.Context(), "renew-ip", Context{}); !errors.Is(err, ErrNoAdapter) {
		t.Fatalf("%v", err)
	}
}
