package report

import (
	"errors"
	"net/netip"
	"slices"
	"strings"

	"sismo/internal/analysis"
	"sismo/internal/model"
)

const (
	FormatPDF  = "pdf"
	FormatHTML = "html"
	FormatCSV  = "csv"
)

var ErrFormat = errors.New("formato de relatório desconhecido")

func Extension(format string) string { return format }

func Render(format string, r analysis.Report, version string) ([]byte, error) {
	switch format {
	case FormatPDF:
		return renderPDF(r, version)
	case FormatHTML:
		return renderHTML(r, version)
	case FormatCSV:
		return renderCSV(r)
	default:
		return nil, ErrFormat
	}
}

func Redact(r analysis.Report) analysis.Report {
	r.Targets = slices.Clone(r.Targets)
	for i, t := range r.Targets {
		if t.Target.Kind != model.TargetInternet {
			r.Targets[i].Target.Address = mask(t.Target.Address)
		}
	}
	r.Apps = slices.Clone(r.Apps)
	for i := range r.Apps {
		if path := r.Apps[i].App.Path; path != "" && !strings.HasPrefix(path, "%") {
			r.Apps[i].App.Path = ""
		}
	}
	a := r.Session.Adapter
	a.Address, a.Gateway = mask(a.Address), mask(a.Gateway)
	a.DNS = slices.Clone(a.DNS)
	for i := range a.DNS {
		a.DNS[i] = mask(a.DNS[i])
	}
	if a.WiFi != nil {
		wifi := *a.WiFi
		wifi.SSID = "oculto"
		a.WiFi = &wifi
	}
	r.Session.Adapter = a
	return r
}

func mask(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return ""
	}
	if ip.Is4() {
		parts := strings.Split(ip.String(), ".")
		return parts[0] + "." + parts[1] + ".x.x"
	}
	prefix, err := ip.Prefix(32)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(prefix.Addr().String(), "::") + ":…"
}
