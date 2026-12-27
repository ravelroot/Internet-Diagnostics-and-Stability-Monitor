package report

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"sismo/internal/analysis"
)

func renderCSV(r analysis.Report) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteString("\ufeff")
	w := csv.NewWriter(&buffer)
	w.Comma, w.UseCRLF = ';', true
	write := func(cells ...string) {
		for i := range cells {
			cells[i] = safeCell(cells[i])
		}
		_ = w.Write(cells)
	}
	number := func(v float64) string { return strings.Replace(strconv.FormatFloat(v, 'f', 2, 64), ".", ",", 1) }

	write("Instabilidades")
	write("Início", "Duração (s)", "O que aconteceu", "Origem", "Pico (ms)", "Perda (%)", "Conexão em uso (%)", "Programa")
	for _, i := range r.Incidents {
		write(i.StartedAt.Format("2006-01-02 15:04:05"), strconv.Itoa(i.Seconds), i.Title, analysis.OriginLabels[i.Origin], number(i.PeakMS), number(i.LossPct), number(i.LinkUsagePct), i.AppName)
	}
	write("")
	write("Programas")
	write("Programa", "Fabricante", "Recebido (bytes)", "Enviado (bytes)", "Rede local (bytes)", "Participação (%)", "Pico (Mbps)", "Retransmissões", "Avaliação")
	for _, a := range r.Apps {
		write(a.App.Name, a.App.Publisher, fmt.Sprint(a.Down), fmt.Sprint(a.Up), fmt.Sprint(a.Local), number(a.SharePct), number(a.PeakMbps), fmt.Sprint(a.Retransmits), analysis.VerdictLabels[a.Verdict])
	}
	write("")
	write("Medições")
	write("Horário", "Internet (ms)", "Roteador (ms)", "Perda (%)", "Download (Mbps)", "Upload (Mbps)", "Sinal do Wi-Fi (%)", "Teste de velocidade")
	optional := func(v *float64) string {
		if v == nil {
			return ""
		}
		return number(*v)
	}
	for i := range r.Trace.Latency {
		at := r.Session.StartedAt.Add(time.Duration(i*r.Trace.StepSeconds) * time.Second)
		testing := ""
		if r.Trace.Testing[i] {
			testing = "sim"
		}
		write(at.Format("2006-01-02 15:04:05"), optional(r.Trace.Latency[i]), optional(r.Trace.Gateway[i]), number(r.Trace.Loss[i]), number(r.Trace.Down[i]), number(r.Trace.Up[i]), strconv.Itoa(r.Trace.Signal[i]), testing)
	}
	w.Flush()
	return buffer.Bytes(), w.Error()
}

func safeCell(text string) string {
	if text == "" {
		return text
	}
	if _, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64); err == nil {
		return text
	}
	if strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
