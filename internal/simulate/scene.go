package simulate

import (
	"math"
	"math/rand/v2"

	"sismo/internal/analysis"
	"sismo/internal/model"
)

type EventKind int

const (
	EventUploadFlood EventKind = iota
	EventDownloadFlood
	EventISPOutage
	EventLocalNoise
	EventISPLoss
	EventDNSFailure
)

type Event struct {
	Kind EventKind
	From int
	To   int
	App  string
}

type Rate struct {
	App         model.App
	Down        float64
	Up          float64
	Retransmits int64
}

type State struct {
	Gateway  float64
	ISP      float64
	Internet []float64
	DNS      float64
	Down     float64
	Up       float64
	Signal   int
	Rates    []Rate
}

type Scene struct {
	Seed     uint64
	DownMbps float64
	UpMbps   float64
	Events   []Event
}

var Apps = []model.App{
	{Key: "chrome.exe", Name: "Google Chrome", Publisher: "Google LLC", Path: `%ProgramFiles%\Google\Chrome\Application\chrome.exe`, Kind: model.AppProgram},
	{Key: "onedrive.exe", Name: "Microsoft OneDrive", Publisher: "Microsoft Corporation", Path: `%LOCALAPPDATA%\Microsoft\OneDrive\OneDrive.exe`, Kind: model.AppProgram},
	{Key: analysis.AppKeyUpdates, Name: "Atualizações do Windows", Publisher: "Microsoft Corporation", Path: `%SystemRoot%\System32\svchost.exe`, Kind: model.AppSystem},
	{Key: "discord.exe", Name: "Discord", Publisher: "Discord Inc.", Path: `%LOCALAPPDATA%\Discord\Discord.exe`, Kind: model.AppProgram},
	{Key: "spotify.exe", Name: "Spotify", Publisher: "Spotify AB", Path: `%APPDATA%\Spotify\Spotify.exe`, Kind: model.AppProgram},
	{Key: "steam.exe", Name: "Steam", Publisher: "Valve Corporation", Path: `%ProgramFiles(x86)%\Steam\steam.exe`, Kind: model.AppProgram},
	{Key: "service:dns", Name: "Serviço de nomes (DNS)", Publisher: "Microsoft Corporation", Path: `%SystemRoot%\System32\svchost.exe`, Kind: model.AppSystem},
	{Key: "msmpeng.exe", Name: "Microsoft Defender", Publisher: "Microsoft Corporation", Path: `%ProgramData%\Microsoft\Windows Defender\Platform\MsMpEng.exe`, Kind: model.AppSystem},
}

func Demo() Scene {
	return Scene{Seed: 7, DownMbps: 320, UpMbps: 160, Events: []Event{
		{EventUploadFlood, 480, 545, "onedrive.exe"},
		{EventISPOutage, 1270, 1288, ""},
		{EventLocalNoise, 1980, 2030, ""},
		{EventDownloadFlood, 2760, 2835, analysis.AppKeyUpdates},
		{EventISPLoss, 3080, 3125, ""},
		{EventDNSFailure, 3300, 3325, ""},
	}}
}

func Calm() Scene { return Scene{Seed: 3, DownMbps: 300, UpMbps: 150} }

func (s Scene) At(second int) State {
	r := rand.New(rand.NewPCG(s.Seed, uint64(second)))
	noise := func(scale float64) float64 { return math.Abs(r.NormFloat64()) * scale }
	st := State{
		Gateway: 1.8 + noise(0.7), ISP: 6.5 + noise(1.1), DNS: 14 + noise(4),
		Internet: []float64{10.5 + noise(1.4), 12.8 + noise(1.6)},
		Signal:   78 + int(4*math.Sin(float64(second)/300)),
	}
	rates := s.background(second, r)
	lose := func(p float64) {
		for i := range st.Internet {
			if r.Float64() < p {
				st.Internet[i] = math.NaN()
			}
		}
		if r.Float64() < p {
			st.ISP = math.NaN()
		}
	}
	for _, e := range s.Events {
		if second < e.From || second > e.To {
			continue
		}
		switch e.Kind {
		case EventUploadFlood, EventDownloadFlood:
			extra := 95 + noise(35)
			st.ISP += extra * 0.8
			for i := range st.Internet {
				st.Internet[i] += extra
			}
			for i := range rates {
				if rates[i].App.Key != e.App {
					continue
				}
				if e.Kind == EventUploadFlood {
					rates[i].Up = s.UpMbps * (0.88 + 0.06*r.Float64())
				} else {
					rates[i].Down = s.DownMbps * (0.86 + 0.06*r.Float64())
				}
				rates[i].Retransmits = int64(r.IntN(6))
			}
		case EventISPOutage:
			st.ISP, st.DNS = math.NaN(), math.NaN()
			for i := range st.Internet {
				st.Internet[i] = math.NaN()
			}
			for i := range rates {
				rates[i].Down, rates[i].Up = 0, 0
			}
		case EventLocalNoise:
			extra := 45 + noise(70)
			st.Gateway += extra
			st.ISP += extra
			st.Signal = 41 + r.IntN(6)
			for i := range st.Internet {
				st.Internet[i] += extra
			}
		case EventISPLoss:
			lose(0.22)
		case EventDNSFailure:
			st.DNS = math.NaN()
		}
	}
	for _, x := range rates {
		st.Down += x.Down
		st.Up += x.Up
	}
	st.Rates = rates
	return st
}

func (s Scene) background(second int, r *rand.Rand) []Rate {
	rates := make([]Rate, len(Apps))
	for i, a := range Apps {
		rates[i].App = a
	}
	wave := 0.5 + 0.5*math.Sin(float64(second)/95)
	rates[0].Down = 2 + 14*wave*r.Float64()
	rates[0].Up = 0.2 + 0.5*r.Float64()
	rates[3].Down, rates[3].Up = 0.08+0.05*r.Float64(), 0.07+0.04*r.Float64()
	if second%30 < 5 {
		rates[4].Down = 1.6 * r.Float64()
	}
	if second%240 < 3 {
		rates[5].Down = 0.6 * r.Float64()
	}
	rates[6].Down, rates[6].Up = 0.002, 0.001
	if second%600 < 8 {
		rates[7].Down, rates[7].Up = 0.9*r.Float64(), 0.1*r.Float64()
	}
	return rates
}

func Targets() []model.Target {
	return []model.Target{
		{ID: 1, Kind: model.TargetGateway, Address: "192.0.2.1", Label: "Roteador"},
		{ID: 2, Kind: model.TargetISP, Address: "198.51.100.1", Label: "Operadora"},
		{ID: 3, Kind: model.TargetInternet, Address: "1.1.1.1", Label: "Cloudflare"},
		{ID: 4, Kind: model.TargetInternet, Address: "8.8.8.8", Label: "Google"},
	}
}

func Adapter() model.Adapter {
	return model.Adapter{Index: 12, Name: "Wi-Fi", Description: "Adaptador sem fio Wi-Fi 6", Kind: model.AdapterWiFi, LinkMbps: 866,
		Address: "192.0.2.24", Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"}, DHCP: true,
		WiFi: &model.WiFi{SSID: "Rede de exemplo", Signal: 78, Channel: 44, Band: "5 GHz", Standard: "Wi-Fi 6", RxMbps: 866, TxMbps: 780}}
}

func (s Scene) Input(session model.Session) analysis.Input {
	targets := Targets()
	in := analysis.Input{Session: session, Targets: make([]analysis.TargetSeries, len(targets)), Apps: make([]analysis.AppSeries, len(Apps))}
	for i, t := range targets {
		in.Targets[i].Target = t
	}
	for i, a := range Apps {
		in.Apps[i].App = a
		in.Apps[i].App.ID = int64(i + 1)
	}
	slots := make([]map[int]*model.TrafficSample, len(Apps))
	for i := range slots {
		slots[i] = map[int]*model.TrafficSample{}
	}
	for sec := range session.ElapsedSeconds {
		st := s.At(sec)
		for i, v := range append([]float64{st.Gateway, st.ISP}, st.Internet...) {
			in.Targets[i].Samples = append(in.Targets[i].Samples, model.PingSample{TargetID: targets[i].ID, Second: sec, RTT: v, Lost: math.IsNaN(v)})
		}
		in.Link = append(in.Link, model.LinkSample{Second: sec, Down: st.Down * 1e6, Up: st.Up * 1e6, Signal: st.Signal})
		if sec%model.SlotSeconds == 0 {
			in.DNS = append(in.DNS, model.DNSSample{Second: sec, MS: st.DNS, Failed: math.IsNaN(st.DNS)})
		}
		for i, x := range st.Rates {
			slot := sec / model.SlotSeconds
			t := slots[i][slot]
			if t == nil {
				t = &model.TrafficSample{AppID: int64(i + 1), Slot: slot}
				slots[i][slot] = t
			}
			t.Down += int64(x.Down * 1e6 / 8)
			t.Up += int64(x.Up * 1e6 / 8)
			t.Retransmits += x.Retransmits
		}
	}
	for i := range slots {
		for _, t := range slots[i] {
			in.Apps[i].Samples = append(in.Apps[i].Samples, *t)
		}
	}
	return in
}
