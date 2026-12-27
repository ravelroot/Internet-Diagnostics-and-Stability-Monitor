package report

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"

	"sismo/internal/analysis"
	"sismo/internal/model"
)

const (
	pageWidth    = 210.0
	pageHeight   = 297.0
	margin       = 16.0
	contentWidth = pageWidth - 2*margin
	bottomLimit  = pageHeight - 18
	fontTitle    = "titulo"
	fontText     = "texto"
	fontStrong   = "forte"
	lineHeight   = 4.8
	corner       = 3.0
)

type rgb struct{ r, g, b int }

var (
	black   = rgb{0, 0, 0}
	white   = rgb{255, 255, 255}
	support = rgb{77, 75, 75}
	wall    = rgb{232, 231, 230}
	table   = rgb{245, 244, 244}
	levels  = map[string]rgb{analysis.LevelGood: {62, 107, 42}, analysis.LevelFair: {122, 90, 18}, analysis.LevelBad: {155, 47, 30}}
	tones   = map[tone]rgb{toneTrace: white, toneAlert: {240, 160, 142}, toneMuted: {110, 107, 107}, toneGrid: {51, 50, 50}, toneLabel: {186, 183, 182}}
)

type document struct {
	*fpdf.Fpdf
	y float64
}

func (d *document) ink(c rgb)    { d.SetTextColor(c.r, c.g, c.b) }
func (d *document) fill(c rgb)   { d.SetFillColor(c.r, c.g, c.b) }
func (d *document) stroke(c rgb) { d.SetDrawColor(c.r, c.g, c.b) }

func (d *document) line(points []point, width float64, color tone) {
	d.stroke(tones[color])
	d.SetLineWidth(width)
	d.MoveTo(points[0].x, points[0].y)
	for _, p := range points[1:] {
		d.LineTo(p.x, p.y)
	}
	d.DrawPath("D")
}

func (d *document) block(x, y, w, h float64, color tone) {
	d.fill(tones[color])
	d.Rect(x, y, w, h, "F")
}

func (d *document) label(x, y float64, text string, right bool) {
	d.SetFont(fontText, "", 6.5)
	d.ink(tones[toneLabel])
	if right {
		x -= d.GetStringWidth(text)
	}
	d.Text(x, y+0.8, text)
}

func (d *document) room(height float64) {
	if d.y+height > bottomLimit {
		d.AddPage()
		d.y = margin
	}
}

func (d *document) measure(font string, size, width float64, text string) []string {
	d.SetFont(font, "", size)
	return d.SplitText(clean(text), width)
}

func (d *document) write(font string, size, x, width, leading float64, color rgb, text string) float64 {
	lines := d.measure(font, size, width, text)
	d.ink(color)
	for i, l := range lines {
		d.Text(x, d.y+leading*(float64(i)+0.78), l)
	}
	return leading * float64(len(lines))
}

func (d *document) paragraph(font string, size, leading float64, color rgb, text string) {
	d.room(leading * float64(len(d.measure(font, size, contentWidth, text))))
	d.y += d.write(font, size, margin, contentWidth, leading, color, text)
}

func (d *document) heading(text string) {
	d.room(30)
	d.y += 9
	d.paragraph(fontTitle, 17, 7.5, black, text)
	d.y += 2.5
}

type cell struct {
	title string
	big   string
	note  string
	level string
}

func (d *document) cells(items []cell, columns int) {
	width := contentWidth / float64(columns)
	for start := 0; start < len(items); start += columns {
		row := items[start:min(start+columns, len(items))]
		height := 0.0
		for _, c := range row {
			h := 9 + lineHeight*float64(len(d.measure(fontText, 9, width-8, c.title))) + 4*float64(len(d.measure(fontText, 8, width-8, c.note)))
			if c.big != "" {
				h += 7.5
			}
			height = math.Max(height, h)
		}
		d.room(height)
		d.stroke(wall)
		d.SetLineWidth(0.2)
		top := d.y
		for i, c := range row {
			x := margin + width*float64(i)
			d.Rect(x, top, width, height, "D")
			d.y = top + 3.5
			d.y += d.write(fontText, 9, x+4, width-8, lineHeight, black, c.title)
			if c.big != "" {
				color := black
				if v, ok := levels[c.level]; ok {
					color = v
				}
				size := 17.0
				if c.level != "" {
					size = 11
				}
				d.y += d.write(fontTitle, size, x+4, width-8, 7.5, color, c.big)
			}
			d.write(fontText, 8, x+4, width-8, 4, support, c.note)
		}
		d.y = top + height
	}
}

type column struct {
	title string
	width float64
	right bool
}

func (d *document) table(columns []column, rows [][]string) {
	header := func() {
		d.fill(table)
		d.Rect(margin, d.y, contentWidth, 7, "F")
		d.SetFont(fontStrong, "", 7.5)
		d.ink(black)
		x := margin
		for _, c := range columns {
			d.place(x, c, c.title, d.y+4.6)
			x += c.width
		}
		d.y += 7
	}
	d.room(22)
	header()
	for _, row := range rows {
		height := 0.0
		wrapped := make([][]string, len(row))
		for i, text := range row {
			wrapped[i] = d.measure(fontText, 8, columns[i].width-4, text)
			height = math.Max(height, 4*float64(len(wrapped[i]))+3)
		}
		if d.y+height > bottomLimit {
			d.AddPage()
			d.y = margin
			header()
		}
		d.SetFont(fontText, "", 8)
		d.ink(black)
		x := margin
		for i, lines := range wrapped {
			for j, l := range lines {
				d.place(x, columns[i], l, d.y+4.3+4*float64(j))
			}
			x += columns[i].width
		}
		d.y += height
		d.stroke(wall)
		d.SetLineWidth(0.2)
		d.Line(margin, d.y, margin+contentWidth, d.y)
	}
}

func (d *document) place(x float64, c column, text string, baseline float64) {
	text = clean(text)
	if c.right {
		x += c.width - 2 - d.GetStringWidth(text)
	} else {
		x += 2
	}
	d.Text(x, baseline, text)
}

func clean(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == utf8.RuneError || r < ' ' && r != '\n':
			return -1
		case r > 0x2122:
			return '?'
		default:
			return r
		}
	}, text)
}

func renderPDF(r analysis.Report, version string) ([]byte, error) {
	d := &document{Fpdf: fpdf.New("P", "mm", "A4", ""), y: margin}
	for _, name := range []string{fontTitle, fontText, fontStrong} {
		raw, err := assets.ReadFile("fonts/" + name + ".ttf")
		if err != nil {
			return nil, err
		}
		d.AddUTF8FontFromBytes(name, "", raw)
	}
	started := r.Session.StartedAt
	d.SetTitle("Relatório do Sismo, "+started.Format("02/01/2006 15:04"), true)
	d.SetCreator("Sismo "+version, true)
	d.SetLang("pt-BR")
	d.SetAutoPageBreak(false, 0)
	d.SetFooterFunc(func() {
		d.SetFont(fontText, "", 7.5)
		d.ink(support)
		d.Text(margin, pageHeight-10, "Sismo "+version+", relatório de "+started.Format("02/01/2006 às 15:04"))
		number := fmt.Sprintf("Página %d", d.PageNo())
		d.Text(pageWidth-margin-d.GetStringWidth(number), pageHeight-10, number)
	})
	d.AddPage()
	d.overview(r)
	d.events(r)
	d.programs(r)
	d.technical(r)
	d.message(r)
	var out bytes.Buffer
	err := d.Output(&out)
	return out.Bytes(), err
}

func (d *document) overview(r analysis.Report) {
	d.paragraph(fontTitle, 26, 10.5, black, r.Headline)
	d.y += 2
	text := r.Summary + " Medido em " + r.Session.StartedAt.Format("02/01/2006 às 15:04")
	if r.Session.ISP != "" {
		text += ", na rede " + r.Session.ISP
	}
	d.paragraph(fontText, 9.5, lineHeight, support, text+".")
	d.y += 5
	scale := newDrum(r.Seconds)
	height := math.Max(26, 9.5*float64(scale.rows))
	d.fill(black)
	d.RoundedRect(margin, d.y, contentWidth, height+17, corner, "1234", "F")
	d.y += 5
	scale.draw(d, r, margin+13, d.y, contentWidth-18, height, 0.22)
	d.y += height + 2
	d.y += d.write(fontText, 7.5, margin+5, contentWidth-10, 4, tones[toneLabel], scale.caption())
	d.y += 10
	summary := []cell{
		{title: "Nota da conexão", big: fmt.Sprintf("%d de 100", r.Score), note: analysis.GradeLabels[r.Grade]},
		{title: "Instabilidades", big: fmt.Sprint(len(r.Incidents)), note: analysis.Duration(r.BadSeconds) + " no total"},
		{title: "Perda de pacotes", big: analysis.Decimal(r.Latency.LossPct) + "%", note: analysis.Whole(r.Latency.Median) + " ms de resposta típica"},
	}
	if r.Speed.Tests > 0 {
		summary = append(summary, cell{title: "Velocidade média", big: analysis.Decimal(r.Speed.DownAvg) + " Mbps", note: analysis.Decimal(r.Speed.UpAvg) + " Mbps de envio"})
	}
	d.cells(summary, len(summary))
	d.heading("Para que ela serve hoje")
	names := map[string]string{analysis.LevelGood: "Funciona bem", analysis.LevelFair: "Pode falhar", analysis.LevelBad: "Vai falhar"}
	uses := make([]cell, len(r.Usages))
	for i, u := range r.Usages {
		uses[i] = cell{title: u.Title, big: names[u.Level], note: u.Reason, level: u.Level}
	}
	d.cells(uses, 3)
	d.heading("O que fazer")
	for _, a := range r.Advice {
		d.room(16)
		d.paragraph(fontStrong, 10, 5.2, black, a.Title)
		d.paragraph(fontText, 9, lineHeight, support, a.Why)
		for _, step := range a.Steps {
			d.room(lineHeight * float64(len(d.measure(fontText, 9, contentWidth-6, step))))
			d.fill(black)
			d.Circle(margin+1.6, d.y+2.6, 0.55, "F")
			d.y += d.write(fontText, 9, margin+5, contentWidth-6, lineHeight, black, step)
		}
		d.y += 3
	}
}

func (d *document) events(r analysis.Report) {
	if len(r.Incidents) == 0 {
		return
	}
	d.heading("O que aconteceu")
	rows := make([][]string, len(r.Incidents))
	for i, inc := range r.Incidents {
		rows[i] = []string{inc.StartedAt.Format("15:04:05"), analysis.Duration(inc.Seconds), inc.Title + ". " + inc.Explanation, analysis.OriginLabels[inc.Origin]}
	}
	d.table([]column{{"Horário", 20, false}, {"Duração", 22, false}, {"O que houve", 100, false}, {"Origem", 36, false}}, rows)
}

func (d *document) programs(r analysis.Report) {
	if len(r.Apps) == 0 {
		return
	}
	d.heading("Quem usou a internet")
	var rows [][]string
	for _, a := range r.Apps {
		if a.Down+a.Up == 0 {
			continue
		}
		rows = append(rows, []string{a.App.Name, analysis.Bytes(a.Down), analysis.Bytes(a.Up), analysis.Decimal(a.PeakMbps) + " Mbps", analysis.VerdictLabels[a.Verdict] + ". " + a.Explanation})
	}
	d.table([]column{{"Programa", 46, false}, {"Recebido", 22, true}, {"Enviado", 22, true}, {"Pico", 24, true}, {"Avaliação", 64, false}}, rows)
}

func (d *document) technical(r analysis.Report) {
	d.heading("Detalhes técnicos")
	var rows [][]string
	for _, t := range r.Targets {
		if !t.Responsive {
			rows = append(rows, []string{t.Target.Label, t.Target.Address, "não responde", "", "", "", "", "", ""})
			continue
		}
		rows = append(rows, []string{t.Target.Label, t.Target.Address, analysis.Decimal(t.LossPct) + "%", analysis.Decimal(t.Min), analysis.Decimal(t.Median), analysis.Decimal(t.P95), analysis.Decimal(t.P99), analysis.Decimal(t.Max), analysis.Decimal(t.Jitter)})
	}
	d.table([]column{{"Destino", 28, false}, {"Endereço", 32, false}, {"Perda", 24, true}, {"Mín.", 15, true}, {"Mediana", 17, true}, {"p95", 15, true}, {"p99", 15, true}, {"Máx.", 16, true}, {"Jitter", 16, true}}, rows)
	d.y += 4
	adapter := r.Session.Adapter
	link := adapter.Description
	if w := adapter.WiFi; w != nil {
		link = fmt.Sprintf("%s, %s em %s, canal %d", adapter.Description, w.Standard, w.Band, w.Channel)
	}
	items := []cell{
		{title: "Disponibilidade", big: analysis.Decimal(r.AvailabilityPct) + "%", note: "tempo com internet"},
		{title: "Qualidade de voz (MOS)", big: analysis.Decimal(r.MOS), note: "máximo 4,5"},
		{title: "DNS", big: analysis.Whole(r.DNS.Median) + " ms", note: fmt.Sprintf("%s%% de falhas em %d consultas", analysis.Decimal(r.DNS.FailedPct), r.DNS.Queries)},
	}
	if r.Speed.BloatGrade != "" {
		items = append(items, cell{title: "Bufferbloat", big: r.Speed.BloatGrade, note: fmt.Sprintf("%s ms parada, %s ms em uso", analysis.Whole(r.Speed.IdleMS), analysis.Whole(r.Speed.LoadedMS))})
	}
	d.cells(items, len(items))
	d.y += 4
	kind := map[string]string{model.AdapterWiFi: "Wi-Fi", model.AdapterEthernet: "cabo", model.AdapterMobile: "rede móvel", model.AdapterVPN: "VPN"}[adapter.Kind]
	if kind == "" {
		kind = "outra"
	}
	d.paragraph(fontText, 8.5, 4.4, support, fmt.Sprintf("Conexão por %s. Placa: %s. Valores em milissegundos. Referência normal: %s ms; instabilidade a partir de %s ms.", kind, link, analysis.Decimal(r.Baseline), analysis.Decimal(r.Threshold)))
}

func (d *document) message(r analysis.Report) {
	relevant := false
	for _, inc := range r.Incidents {
		relevant = relevant || inc.Origin == analysis.OriginISP
	}
	if !relevant && (r.Speed.PlanDownPct == 0 || r.Speed.PlanDownPct >= 70) {
		return
	}
	height := 18.0
	for _, paragraph := range strings.Split(r.ISPText, "\n") {
		height += lineHeight * float64(max(1, len(d.measure(fontText, 9, contentWidth, paragraph))))
	}
	d.room(height)
	d.heading("Texto pronto para a operadora")
	for _, paragraph := range strings.Split(r.ISPText, "\n") {
		if paragraph == "" {
			d.y += 2
			continue
		}
		d.paragraph(fontText, 9, lineHeight, black, paragraph)
	}
}
