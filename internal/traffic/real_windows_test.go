package traffic

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestRealTrafficIsCountedPerProgram(t *testing.T) {
	if os.Getenv("SISMO_TESTE_REAL") == "" {
		t.Skip("defina SISMO_TESTE_REAL=1 num Windows de verdade")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("precisa de administrador")
	}
	m, err := NewMeter()
	if err != nil {
		t.Fatal(err)
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	const size = 5_000_000
	if out, err := exec.Command(filepath.Join(system, "curl.exe"), "-sf", "-o", "NUL", "https://speed.cloudflare.com/__down?bytes=5000000").CombinedOutput(); err != nil {
		t.Skipf("sem acesso ao servidor de teste: %v %s", err, out)
	}
	received := int64(0)
	for deadline := time.Now().Add(8 * time.Second); received < size && time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		for _, u := range m.Snapshot() {
			if u.App.Key == "curl.exe" || u.App.Key == "unknown" {
				received += u.Down
			}
		}
	}
	if received < size || received > 2*size {
		t.Errorf("o curl baixou %d bytes e o Sismo contou %d", size, received)
	}
	if err := m.Close(); err != nil {
		t.Errorf("encerrar: %v", err)
	}
}
