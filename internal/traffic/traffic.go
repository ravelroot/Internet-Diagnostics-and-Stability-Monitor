package traffic

import (
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"sismo/internal/analysis"
	"sismo/internal/model"
)

type Usage struct {
	App         model.App `json:"app"`
	PID         uint32    `json:"pid"`
	Down        int64     `json:"down"`
	Up          int64     `json:"up"`
	Local       int64     `json:"local"`
	Retransmits int64     `json:"retransmits"`
	Connections int       `json:"connections"`
}

type Meter interface {
	Snapshot() []Usage
	PerApp() bool
	Close() error
}

type counters struct {
	down, up, local, retransmits int64
}

type direction int

const (
	received direction = iota
	sent
	retransmitted
)

func (c *counters) add(kind direction, bytes int64, local bool) {
	switch {
	case kind == retransmitted:
		c.retransmits++
	case local:
		c.local += bytes
	case kind == received:
		c.down += bytes
	default:
		c.up += bytes
	}
}

var sharedSpace = netip.MustParsePrefix("100.64.0.0/10")

func isPrivate(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() || a.IsLoopback() || sharedSpace.Contains(a) || a == netip.AddrFrom4([4]byte{255, 255, 255, 255})
}

func classify(a, b netip.Addr) (local, ignore bool) {
	if a.Unmap().IsLoopback() || b.Unmap().IsLoopback() || a == b {
		return false, true
	}
	return isPrivate(a) && isPrivate(b), false
}

type serviceInfo struct{ name, display string }

var updateServices = []string{"wuauserv", "dosvc", "bits", "usosvc", "waasmedicsvc"}

func serviceApp(services []serviceInfo, path string) model.App {
	app := model.App{Publisher: "Microsoft Corporation", Path: path, Kind: model.AppSystem}
	for _, s := range services {
		if slices.Contains(updateServices, strings.ToLower(s.name)) {
			app.Key, app.Name = analysis.AppKeyUpdates, "Atualizações do Windows"
			return app
		}
	}
	if len(services) == 0 {
		app.Key, app.Name = "service:unknown", "Serviço do Windows"
		return app
	}
	first := services[0]
	app.Key, app.Name = "service:"+serviceKey(first.name), first.display
	if strings.EqualFold(first.name, "dnscache") {
		app.Name = "Serviço de nomes (DNS)"
	}
	if app.Name == "" {
		app.Name = first.name
	}
	return app
}

var perUserSuffix = regexp.MustCompile(`_[0-9a-f]{4,}$`)

func serviceKey(name string) string {
	return perUserSuffix.ReplaceAllString(strings.ToLower(name), "")
}

func programApp(path, description, publisher string, system bool) model.App {
	name := strings.TrimSpace(description)
	base := baseName(path)
	if name == "" {
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	kind := model.AppProgram
	if system {
		kind = model.AppSystem
	}
	return model.App{Key: strings.ToLower(base), Name: name, Publisher: strings.TrimSpace(publisher), Path: path, Kind: kind}
}

func baseName(path string) string {
	return path[strings.LastIndexAny(path, `\/`)+1:]
}

type folder struct{ variable, path string }

func hideUser(path string, folders []folder) string {
	for _, f := range folders {
		if f.path == "" || len(path) < len(f.path) || !strings.EqualFold(path[:len(f.path)], f.path) {
			continue
		}
		if rest := path[len(f.path):]; rest == "" || rest[0] == '\\' {
			return "%" + f.variable + "%" + rest
		}
	}
	return path
}

func merge(items []Usage) []Usage {
	index := map[string]int{}
	var out []Usage
	for _, u := range items {
		i, ok := index[u.App.Key]
		if !ok {
			index[u.App.Key] = len(out)
			out = append(out, u)
			continue
		}
		if u.Down+u.Up > out[i].Down+out[i].Up {
			out[i].PID = u.PID
		}
		out[i].Down += u.Down
		out[i].Up += u.Up
		out[i].Local += u.Local
		out[i].Retransmits += u.Retransmits
		out[i].Connections += u.Connections
	}
	slices.SortStableFunc(out, func(a, b Usage) int {
		if d := (b.Down + b.Up) - (a.Down + a.Up); d != 0 {
			if d > 0 {
				return 1
			}
			return -1
		}
		return b.Connections - a.Connections
	})
	return out
}
