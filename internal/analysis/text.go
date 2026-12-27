package analysis

import (
	"fmt"
	"strings"

	"sismo/internal/model"
)

var OriginLabels = map[Origin]string{
	OriginLocal:      "Dentro da sua casa",
	OriginCongestion: "Conexão cheia",
	OriginISP:        "Operadora",
	OriginRoute:      "Depois da operadora",
	OriginDNS:        "Serviço de nomes (DNS)",
	OriginUnknown:    "Não identificada",
}

var KindLabels = map[IncidentKind]string{
	KindOutage:  "Internet caiu",
	KindLoss:    "Perda de pacotes",
	KindLatency: "Resposta lenta",
	KindJitter:  "Oscilação",
	KindDNS:     "Falha ao encontrar sites",
	KindLocal:   "Rede de casa instável",
}

var GradeLabels = map[string]string{
	GradeStable:   "Estável",
	GradeGood:     "Boa, com pequenos tremores",
	GradeUnstable: "Instável",
	GradeBad:      "Muito instável",
}

var VerdictLabels = map[Verdict]string{
	VerdictCulprit: "Causou instabilidade",
	VerdictSuspect: "Pode estar atrapalhando",
	VerdictHeavy:   "Usa bastante, sem atrapalhar",
	VerdictClear:   "Não atrapalhou",
}

func incidentText(inc Incident, baseline float64) (string, string) {
	title := KindLabels[inc.Kind]
	length := Duration(inc.Seconds)
	var what string
	switch inc.Kind {
	case KindOutage:
		what = fmt.Sprintf("Nada respondeu por %s.", length)
	case KindLoss:
		what = fmt.Sprintf("%s%% dos dados não chegaram durante %s. Isso causa travadas em chamadas e jogos.", Decimal(inc.LossPct), length)
	case KindLatency:
		what = fmt.Sprintf("A resposta passou de %s ms para até %s ms por %s.", Whole(baseline), Whole(inc.PeakMS), length)
	case KindJitter:
		what = fmt.Sprintf("O tempo de resposta ficou subindo e descendo por %s, chegando a %s ms.", length, Whole(inc.PeakMS))
	case KindDNS:
		what = fmt.Sprintf("Por %s o computador não conseguiu encontrar o endereço dos sites, mesmo com a internet funcionando.", length)
	case KindLocal:
		what = fmt.Sprintf("O caminho entre o computador e o roteador ficou lento por %s, chegando a %s ms.", length, Whole(inc.PeakMS))
	}
	var why string
	switch inc.Origin {
	case OriginLocal:
		why = "O problema começou entre o computador e o roteador."
	case OriginCongestion:
		why = fmt.Sprintf("A conexão estava com %s%% da capacidade em uso.", Whole(inc.LinkUsagePct))
		if inc.AppName != "" {
			why = fmt.Sprintf("%s estava usando %s%% do tráfego e a conexão estava cheia.", inc.AppName, Whole(inc.AppSharePct))
		}
	case OriginISP:
		why = "O roteador respondia normalmente: a falha estava na rede da operadora."
	case OriginRoute:
		why = "O roteador e a operadora respondiam: a falha estava mais adiante, fora do seu controle."
	case OriginUnknown:
		why = "O roteador não responde a testes, então não dá para separar a sua rede da operadora."
	}
	return title, strings.TrimSpace(what + " " + why)
}

func appText(r AppReport) string {
	switch r.Verdict {
	case VerdictCulprit:
		return fmt.Sprintf("Era quem mais usava a conexão em %s de instabilidade.", momentCount(r.Incidents))
	case VerdictSuspect:
		return fmt.Sprintf("Com ele ativo, a resposta sobe de %s ms para %s ms.", Whole(r.LatencyInactive), Whole(r.LatencyActive))
	case VerdictHeavy:
		return fmt.Sprintf("Usou %s%% do tráfego, mas a resposta não piorou.", Whole(r.SharePct))
	default:
		return "Não teve relação com as instabilidades."
	}
}

func momentCount(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "momento", "momentos"))
}

func headline(r Report) (string, string) {
	if r.Measured == 0 {
		return "Ainda não há dados suficientes", "Deixe o diagnóstico rodar por alguns minutos."
	}
	if !r.Latency.Responsive {
		return "Sem acesso à internet", "Nenhum servidor respondeu durante a medição. Veja as soluções sugeridas."
	}
	period := Duration(r.Seconds)
	if len(r.Incidents) == 0 {
		return "Sua internet ficou estável", fmt.Sprintf("Em %s de medição não houve queda, perda nem lentidão fora do normal.", period)
	}
	n := len(r.Incidents)
	text := fmt.Sprintf("Em %s de medição houve %d %s, somando %s.", period, n, plural(n, "instabilidade", "instabilidades"), Duration(r.BadSeconds))
	if main, count := mainOrigin(r.Incidents); main != OriginUnknown {
		text += " " + originSentence(main, count, n)
	}
	switch r.Grade {
	case GradeStable:
		return "Sua internet está estável", text
	case GradeGood:
		return "Sua internet está boa, com pequenos tremores", text
	case GradeUnstable:
		return "Sua internet está instável", text
	default:
		return "Sua internet está muito instável", text
	}
}

func mainOrigin(incidents []Incident) (Origin, int) {
	weight := map[Origin]int{}
	count := map[Origin]int{}
	for _, i := range incidents {
		weight[i.Origin] += i.Seconds * i.Severity
		count[i.Origin]++
	}
	best := OriginUnknown
	for _, o := range []Origin{OriginLocal, OriginCongestion, OriginISP, OriginRoute, OriginDNS} {
		if weight[o] > weight[best] {
			best = o
		}
	}
	return best, count[best]
}

func originSentence(o Origin, count, total int) string {
	scope := "A principal causa"
	if count == total {
		scope = "A causa"
	}
	switch o {
	case OriginLocal:
		return scope + " está dentro de casa, entre o computador e o roteador."
	case OriginCongestion:
		return scope + " foi a conexão cheia: programas usaram quase tudo ao mesmo tempo."
	case OriginISP:
		return scope + " está na rede da operadora."
	case OriginRoute:
		return scope + " está fora da sua casa e da operadora."
	case OriginDNS:
		return scope + " foi o serviço que encontra os endereços dos sites."
	}
	return ""
}

func ispText(r Report) string {
	var b strings.Builder
	name := r.Session.ISP
	if name == "" {
		name = "operadora"
	}
	started := r.Session.StartedAt
	fmt.Fprintf(&b, "Olá, %s. Medi a minha conexão em %s, a partir das %s, por %s.\n\n", name, started.Format("02/01/2006"), started.Format("15:04"), Duration(r.Seconds))
	fmt.Fprintf(&b, "Resultado: %s%% de perda de pacotes, resposta média de %s ms (pior caso %s ms) e %s de internet disponível.\n",
		Decimal(r.Latency.LossPct), Whole(r.Latency.Avg), Whole(r.Latency.Max), Decimal(r.AvailabilityPct)+"%")
	if r.Speed.Tests > 0 {
		fmt.Fprintf(&b, "Velocidade média: %s Mbps de download e %s Mbps de upload", Decimal(r.Speed.DownAvg), Decimal(r.Speed.UpAvg))
		if r.Speed.PlanDownPct > 0 {
			fmt.Fprintf(&b, " (%s%% do download contratado)", Whole(r.Speed.PlanDownPct))
		}
		b.WriteString(".\n")
	}
	listed := 0
	for _, inc := range r.Incidents {
		if inc.Origin != OriginISP && inc.Origin != OriginRoute {
			continue
		}
		if listed == 0 {
			b.WriteString("\nFalhas com o meu roteador respondendo normalmente:\n")
		}
		if listed == 12 {
			b.WriteString("- e outras no relatório completo\n")
			break
		}
		fmt.Fprintf(&b, "- %s, %s, %s\n", inc.StartedAt.Format("15:04:05"), strings.ToLower(inc.Title), Duration(inc.Seconds))
		listed++
	}
	if r.Session.Adapter.Kind == model.AdapterEthernet {
		b.WriteString("\nO computador estava ligado ao roteador por cabo.")
	}
	b.WriteString("\nPeço a verificação da linha e do sinal até a minha casa. Posso enviar o relatório completo.")
	return b.String()
}
