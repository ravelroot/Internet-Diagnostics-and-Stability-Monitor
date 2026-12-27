package report

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"strings"

	"sismo/internal/analysis"
)

//go:embed fonts/*.ttf relatorio.html
var assets embed.FS

type svg struct{ strings.Builder }

var svgTones = map[tone]string{toneTrace: "#fff", toneAlert: "#F0A08E", toneMuted: "#6E6B6B", toneGrid: "#333232", toneLabel: "#BAB7B6"}

func (s *svg) line(points []point, width float64, color tone) {
	fmt.Fprintf(s, `<polyline fill="none" stroke="%s" stroke-width="%.2f" stroke-linejoin="round" points="`, svgTones[color], width)
	for _, p := range points {
		fmt.Fprintf(s, "%.1f,%.1f ", p.x, p.y)
	}
	s.WriteString(`"/>`)
}

func (s *svg) block(x, y, w, h float64, color tone) {
	fmt.Fprintf(s, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x, y, w, h, svgTones[color])
}

func (s *svg) label(x, y float64, text string, right bool) {
	anchor := "start"
	if right {
		anchor = "end"
	}
	fmt.Fprintf(s, `<text x="%.1f" y="%.1f" fill="%s" font-size="12" text-anchor="%s" dominant-baseline="middle">%s</text>`, x, y, svgTones[toneLabel], anchor, template.HTMLEscapeString(text))
}

func font(name string) (string, error) {
	raw, err := assets.ReadFile("fonts/" + name)
	return base64.StdEncoding.EncodeToString(raw), err
}

var functions = template.FuncMap{
	"inteiro": analysis.Whole, "decimal": analysis.Decimal, "bytes": analysis.Bytes, "duracao": analysis.Duration,
	"origem":   func(o analysis.Origin) string { return analysis.OriginLabels[o] },
	"veredito": func(v analysis.Verdict) string { return analysis.VerdictLabels[v] },
	"nivel": func(level string) string {
		return map[string]string{"good": "Funciona bem", "fair": "Pode falhar", "bad": "Vai falhar"}[level]
	},
	"largura": func(v float64) template.CSS { return template.CSS(fmt.Sprintf("width:%.1f%%", max(0.5, min(100, v)))) },
}

func renderHTML(r analysis.Report, version string) ([]byte, error) {
	source, err := assets.ReadFile("relatorio.html")
	if err != nil {
		return nil, err
	}
	page, err := template.New("relatorio").Funcs(functions).Parse(string(source))
	if err != nil {
		return nil, err
	}
	title, err := font("titulo.ttf")
	if err != nil {
		return nil, err
	}
	text, err := font("texto.ttf")
	if err != nil {
		return nil, err
	}
	strong, err := font("forte.ttf")
	if err != nil {
		return nil, err
	}
	const width, rowHeight = 1000.0, 46.0
	d := newDrum(r.Seconds)
	height := rowHeight * float64(d.rows)
	var drawing svg
	fmt.Fprintf(&drawing, `<svg viewBox="0 0 %.0f %.0f" role="img" aria-label="Tremores da conexão ao longo do tempo">`, width, height)
	d.draw(&drawing, r, 52, 0, width-56, height, 1.3)
	drawing.WriteString(`</svg>`)
	var out bytes.Buffer
	err = page.Execute(&out, map[string]any{
		"R": r, "Versao": version, "Grafico": template.HTML(drawing.String()), "Legenda": d.caption(), "Nota": analysis.GradeLabels[r.Grade],
		"Titulo": template.CSS(title), "Texto": template.CSS(text), "Forte": template.CSS(strong),
		"Inicio": r.Session.StartedAt.Format("02/01/2006 às 15:04"),
	})
	return out.Bytes(), err
}
