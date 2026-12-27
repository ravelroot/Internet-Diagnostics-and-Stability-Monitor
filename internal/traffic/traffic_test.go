package traffic

import (
	"encoding/binary"
	"net/netip"
	"testing"

	"sismo/internal/analysis"
	"sismo/internal/model"
)

func payload(pid, size uint32, addresses ...string) []byte {
	data := binary.LittleEndian.AppendUint32(nil, pid)
	data = binary.LittleEndian.AppendUint32(data, size)
	for _, a := range addresses {
		data = append(data, netip.MustParseAddr(a).AsSlice()...)
	}
	return append(data, make([]byte, 28)...)
}

func TestDecodeEvents(t *testing.T) {
	cases := []struct {
		id   uint16
		data []byte
		kind direction
		ok   bool
	}{
		{eventTCPSend4, payload(10, 1500, "203.0.113.5", "192.168.0.2"), sent, true},
		{eventTCPReceive4, payload(10, 1500, "203.0.113.5", "192.168.0.2"), received, true},
		{eventUDPReceive6, payload(10, 1200, "2001:db8::1", "2001:db8::2"), received, true},
		{eventTCPRetransmit6, payload(10, 0, "2001:db8::1", "2001:db8::2"), retransmitted, true},
		{12, payload(10, 0, "203.0.113.5", "192.168.0.2"), 0, false},
		{eventTCPSend6, payload(10, 1, "203.0.113.5")[:20], 0, false},
		{eventTCPSend4, nil, 0, false},
	}
	for _, c := range cases {
		e, ok := decode(c.id, c.data)
		if ok != c.ok || ok && (e.pid != 10 || e.kind != c.kind) {
			t.Errorf("evento %d: %+v %v", c.id, e, ok)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(uint16(eventTCPSend4), payload(1, 2, "203.0.113.5", "192.168.0.2"))
	f.Add(uint16(eventUDPReceive6), payload(1, 2, "2001:db8::1", "2001:db8::2"))
	f.Fuzz(func(t *testing.T, id uint16, data []byte) {
		if e, ok := decode(id, data); ok {
			classify(e.addresses[0], e.addresses[1])
		}
	})
}

func TestClassify(t *testing.T) {
	cases := []struct {
		a, b          string
		local, ignore bool
	}{
		{"203.0.113.5", "192.168.0.2", false, false},
		{"192.168.0.1", "192.168.0.2", true, false},
		{"127.0.0.1", "127.0.0.1", false, true},
		{"239.255.255.250", "192.168.0.2", true, false},
		{"::1", "::1", false, true},
		{"2606:4700::1", "2804:14d::9", false, false},
	}
	for _, c := range cases {
		local, ignore := classify(netip.MustParseAddr(c.a), netip.MustParseAddr(c.b))
		if local != c.local || ignore != c.ignore {
			t.Errorf("%s e %s: local %v, ignorar %v", c.a, c.b, local, ignore)
		}
	}
}

func TestServiceNames(t *testing.T) {
	if a := serviceApp([]serviceInfo{{"DoSvc", "Otimização de Entrega"}}, ""); a.Key != analysis.AppKeyUpdates {
		t.Errorf("%+v", a)
	}
	if a := serviceApp([]serviceInfo{{"CDPUserSvc_3f2a1", "Plataforma"}}, ""); a.Key != "service:cdpusersvc" || a.Kind != model.AppSystem {
		t.Errorf("%+v", a)
	}
	if a := serviceApp(nil, ""); a.Name == "" {
		t.Error("serviço sem nome")
	}
}

func TestUserFolderIsHidden(t *testing.T) {
	folders := []folder{{"LOCALAPPDATA", `C:\Users\maria\AppData\Local`}, {"USERPROFILE", `C:\Users\maria`}}
	cases := map[string]string{
		`c:\users\MARIA\AppData\Local\App\app.exe`: `%LOCALAPPDATA%\App\app.exe`,
		`C:\Users\maria\app.exe`:                   `%USERPROFILE%\app.exe`,
		`C:\Users\mariana\app.exe`:                 `C:\Users\mariana\app.exe`,
	}
	for path, want := range cases {
		if got := hideUser(path, folders); got != want {
			t.Errorf("%s: obtive %s", path, got)
		}
	}
}

func TestMergeSumsProcessesOfTheSameProgram(t *testing.T) {
	chrome := programApp(`C:\Program Files\Google\Chrome\chrome.exe`, "Google Chrome", "Google LLC", false)
	out := merge([]Usage{{App: chrome, PID: 1, Down: 10}, {App: programApp("discord.exe", "", "", false), PID: 3, Down: 50}, {App: chrome, PID: 2, Down: 100, Connections: 2}})
	if len(out) != 2 || out[0].Down != 110 || out[0].PID != 2 || out[1].App.Name != "discord" {
		t.Fatalf("%+v", out)
	}
}
