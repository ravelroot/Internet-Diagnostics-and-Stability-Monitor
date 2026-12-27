package report

import (
	"bytes"
	"encoding/csv"
	"os"
	"strings"
	"testing"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
	"sismo/internal/simulate"
)

func sample(seconds int, scene simulate.Scene) analysis.Report {
	session := model.Session{ID: 1, StartedAt: time.Date(2026, 5, 4, 20, 0, 0, 0, time.Local), PlannedSeconds: 3600, ElapsedSeconds: seconds, Status: model.SessionCompleted,
		Adapter: simulate.Adapter(), ISP: "Operadora Exemplo", PerApp: true}
	in := scene.Input(session)
	if seconds > 0 {
		in.SpeedTests = []model.SpeedTest{{DownMbps: scene.DownMbps, UpMbps: scene.UpMbps, PingMS: 11, LoadedDownMS: 48, LoadedUpMS: 96}}
	}
	return analysis.Analyze(in)
}

func TestEveryFormatRenders(t *testing.T) {
	reports := map[string]analysis.Report{"completo": sample(3600, simulate.Demo()), "calmo": sample(900, simulate.Calm()), "vazio": sample(0, simulate.Calm()), "longo": sample(10800, simulate.Demo())}
	for name, r := range reports {
		for format, prefix := range map[string]string{FormatPDF: "%PDF-", FormatHTML: "<!DOCTYPE html>", FormatCSV: "\ufeffInstabilidades"} {
			content, err := Render(format, Redact(r), "teste")
			if err != nil || !bytes.HasPrefix(content, []byte(prefix)) {
				t.Errorf("%s em %s: %v", name, format, err)
			}
			if dir := os.Getenv("SISMO_AMOSTRAS"); dir != "" {
				if err := os.WriteFile(dir+"/"+name+"."+format, content, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if _, err := Render("exe", reports["calmo"], ""); err == nil {
		t.Error("aceitou formato desconhecido")
	}
}

func TestRedactHidesPersonalData(t *testing.T) {
	r := sample(600, simulate.Demo())
	r.Session.Adapter.WiFi.SSID = "Casa da Maria"
	r.Session.Adapter.DNS = []string{"2001:db8:1:2::53", "192.168.0.1"}
	r.Apps[0].App.Path = `D:\Maria\programa.exe`
	hidden := Redact(r)
	for _, format := range []string{FormatHTML, FormatCSV} {
		content, err := Render(format, hidden, "teste")
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"Maria", "192.0.2.1", "198.51.100.1"} {
			if bytes.Contains(content, []byte(secret)) {
				t.Errorf("%s expõe %q", format, secret)
			}
		}
	}
	if hidden.Session.Adapter.DNS[0] != "2001:db8:…" || hidden.Session.Adapter.DNS[1] != "192.168.x.x" {
		t.Errorf("DNS: %v", hidden.Session.Adapter.DNS)
	}
	if r.Session.Adapter.WiFi.SSID != "Casa da Maria" || r.Targets[0].Target.Address != "192.0.2.1" {
		t.Error("a versão original foi alterada")
	}
}

func TestHostileNamesAreNeutralized(t *testing.T) {
	r := sample(600, simulate.Demo())
	r.Apps[0].App.Name = `<script>alert(1)</script>`
	r.Apps[1].App.Name = `=HYPERLINK("http://example.com")`
	r.Session.ISP = `<img src=x onerror=alert(1)>`
	page, err := Render(FormatHTML, r, "teste")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("<script>alert")) || bytes.Contains(page, []byte("<img src=x")) {
		t.Error("HTML injetado")
	}
	sheet, err := Render(FormatCSV, r, "teste")
	if err != nil {
		t.Fatal(err)
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(sheet), "\ufeff")))
	reader.Comma, reader.FieldsPerRecord = ';', -1
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if strings.HasPrefix(row[0], "=") {
			t.Errorf("fórmula na planilha: %s", row[0])
		}
	}
	if _, err := Render(FormatPDF, r, "teste"); err != nil {
		t.Fatal(err)
	}
}

func TestDrumFitsEveryDuration(t *testing.T) {
	for _, seconds := range []int{0, 1, 300, 900, 1800, 3600, 10800} {
		d := newDrum(seconds)
		if d.rows < 1 || d.rows > maxRows || d.rows*d.rowSeconds < seconds {
			t.Errorf("%d s: %+v", seconds, d)
		}
	}
	if d := newDrum(3600); d.rows != 6 {
		t.Errorf("uma hora em %d linhas", d.rows)
	}
}
