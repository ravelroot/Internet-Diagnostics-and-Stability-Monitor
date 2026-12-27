package analysis

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"sismo/internal/model"
)

const (
	RemedyFlushDNS    = "flush-dns"
	RemedyFastDNS     = "fast-dns"
	RemedyRenewIP     = "renew-ip"
	RemedyAdapter     = "restart-adapter"
	RemedyWiFiPower   = "wifi-power"
	RemedyUpdates     = "limit-updates"
	RemedyAutotuning  = "autotuning"
	RemedyReset       = "reset-network"
	RemedyCloseApp    = "close-app"
	weakSignalPct     = 60
	slowDNSMS         = 80.0
	manyLocalIncident = 3
)

func advise(r Report, in Input) []Advice {
	var out []Advice
	add := func(a Advice) { out = append(out, a) }
	seconds := map[Origin]int{}
	count := map[Origin]int{}
	for _, inc := range r.Incidents {
		seconds[inc.Origin] += inc.Seconds
		count[inc.Origin]++
	}
	wifi := in.Session.Adapter.Kind == model.AdapterWiFi

	if !r.Latency.Responsive && r.Measured > 0 {
		add(Advice{ID: "no-internet", Priority: 100, Title: "Reinicie o roteador e a conexão",
			Why: "Nenhum servidor respondeu durante a medição.",
			Steps: []string{"Tire o roteador da tomada, espere 30 segundos e ligue de novo.",
				"Espere 3 minutos até as luzes ficarem fixas.",
				"Se nada mudar, use a correção automática do Sismo para reiniciar a placa de rede do computador."},
			RemedyID: RemedyAdapter})
	}
	if count[OriginLocal] > 0 {
		why := fmt.Sprintf("Em %s a falha estava entre o computador e o roteador.", momentCount(count[OriginLocal]))
		if wifi {
			add(Advice{ID: "wifi-position", Priority: 90, Title: "Melhore o sinal do Wi-Fi", Why: why,
				Steps: []string{"Fique mais perto do roteador ou tire obstáculos do caminho, como paredes, espelhos e micro-ondas.",
					"Se o roteador tiver duas redes, conecte na de 5 GHz.",
					"Para jogos e reuniões, use um cabo de rede."}})
			add(Advice{ID: "wifi-power", Priority: 80, Title: "Desligue a economia de energia do Wi-Fi",
				Why:      "O Windows pode reduzir a potência da placa para poupar bateria, e isso causa oscilações.",
				Steps:    []string{"Use a correção automática do Sismo. O consumo de bateria aumenta um pouco e dá para desfazer."},
				RemedyID: RemedyWiFiPower})
		} else {
			add(Advice{ID: "cable", Priority: 90, Title: "Confira o cabo de rede", Why: why,
				Steps: []string{"Desconecte e reconecte o cabo nas duas pontas até ouvir o clique.",
					"Teste outra porta do roteador.",
					"Se tiver outro cabo, troque: cabo dobrado ou antigo costuma falhar."}})
		}
		if count[OriginLocal] >= manyLocalIncident {
			add(Advice{ID: "adapter", Priority: 70, Title: "Reinicie a placa de rede do computador",
				Why:      "A repetição das falhas pode ser um travamento da placa de rede.",
				Steps:    []string{"Use a correção automática do Sismo. A internet cai por alguns segundos e volta sozinha."},
				RemedyID: RemedyAdapter})
		}
	}
	if count[OriginCongestion] > 0 {
		names := culprits(r.Apps)
		why := fmt.Sprintf("Em %s a conexão estava cheia.", momentCount(count[OriginCongestion]))
		if len(names) > 0 {
			why += " Quem mais usou: " + strings.Join(names, ", ") + "."
		}
		steps := []string{"Pause downloads e envios grandes antes de reuniões, aulas e jogos.",
			"Programe backups e atualizações para a madrugada."}
		if r.Speed.BloatGrade == "D" || r.Speed.BloatGrade == "F" || r.Speed.BloatGrade == "C" {
			steps = append(steps, "No roteador, ligue o controle de banda (QoS ou SQM). Ele impede que um download trave o resto da casa.")
		}
		add(Advice{ID: "congestion", Priority: 88, Title: "Alivie a conexão nos horários importantes", Why: why, Steps: steps})
		if usesUpdates(r.Apps) {
			add(Advice{ID: "updates", Priority: 86, Title: "Limite as atualizações do Windows em segundo plano",
				Why:      "O Windows baixou atualizações enquanto a conexão estava instável.",
				Steps:    []string{"Use a correção automática do Sismo: as atualizações continuam, com no máximo 20% da velocidade. Dá para desfazer."},
				RemedyID: RemedyUpdates})
		}
		for _, a := range r.Apps {
			if a.Verdict == VerdictCulprit && a.App.Kind == model.AppProgram {
				add(Advice{ID: "close-app", Priority: 84, Title: "Feche ou pause " + a.App.Name, Why: a.Explanation,
					Steps: []string{"Abra o programa e pause o download, o envio ou a sincronização.",
						"Se não estiver usando, feche. Na tela Programas dá para fechar com um clique."}})
				break
			}
		}
	}
	if count[OriginISP] > 0 {
		add(Advice{ID: "isp", Priority: 92, Title: "Fale com a operadora",
			Why: fmt.Sprintf("Em %s o seu roteador respondia e a rede da operadora falhava.", momentCount(count[OriginISP])),
			Steps: []string{"Reinicie o roteador uma vez e repita o diagnóstico.",
				"Se a falha continuar, copie o texto pronto deste relatório e envie para a operadora.",
				"Guarde o número de protocolo do atendimento."}})
	}
	if count[OriginRoute] > 0 {
		add(Advice{ID: "route", Priority: 40, Title: "Aguarde e meça de novo",
			Why:   fmt.Sprintf("Em %s a falha estava depois da operadora.", momentCount(count[OriginRoute])),
			Steps: []string{"Esse tipo de falha costuma passar sozinho.", "Se repetir todos os dias no mesmo horário, avise a operadora."}})
	}
	if count[OriginDNS] > 0 || r.DNS.FailedPct >= 2 {
		add(Advice{ID: "dns", Priority: 85, Title: "Limpe os endereços guardados e troque o DNS",
			Why: "O computador não encontrou os sites mesmo com a internet funcionando.",
			Steps: []string{"Use a correção automática do Sismo para trocar o serviço de nomes por um mais confiável.",
				"Se estiver numa rede de empresa, fale antes com o suporte. Dá para desfazer."},
			RemedyID: RemedyFastDNS})
	} else if r.DNS.Median > slowDNSMS {
		add(Advice{ID: "dns-slow", Priority: 60, Title: "Troque o serviço que encontra os sites (DNS)",
			Why:      fmt.Sprintf("Encontrar cada site leva %s ms. O esperado é menos de %s ms.", Whole(r.DNS.Median), Whole(slowDNSMS)),
			Steps:    []string{"Use a correção automática do Sismo. Dá para desfazer a qualquer momento."},
			RemedyID: RemedyFastDNS})
	}
	if wifi && count[OriginLocal] == 0 && weakSignal(in.Link) {
		add(Advice{ID: "weak-signal", Priority: 65, Title: "Chegue mais perto do roteador",
			Why:   "O sinal do Wi-Fi ficou fraco durante a medição.",
			Steps: []string{"Abaixo de 60% de sinal, a velocidade cai e a conexão fica sensível a interferências."}})
	}
	if r.Speed.PlanDownPct > 0 && r.Speed.PlanDownPct < 70 {
		a := Advice{ID: "plan", Priority: 75, Title: "A velocidade está abaixo do que você contratou",
			Why:   fmt.Sprintf("Você recebeu, em média, %s%% do download do seu plano.", Whole(r.Speed.PlanDownPct)),
			Steps: []string{"Repita o teste com cabo de rede e sem outros aparelhos usando a internet.", "Se continuar baixo, envie o relatório para a operadora."}}
		if wifi {
			a.Steps[0] = "O Wi-Fi reduz a velocidade. Repita o teste com cabo de rede antes de reclamar."
		}
		add(a)
	}
	if len(out) == 0 {
		add(Advice{ID: "none", Priority: 0, Title: "Nada para corrigir", Why: "A conexão se comportou bem.",
			Steps: []string{"Se notar algum problema, rode o diagnóstico no horário em que ele costuma acontecer."}})
	}
	slices.SortStableFunc(out, func(a, b Advice) int { return cmp.Compare(b.Priority, a.Priority) })
	return out
}

func culprits(apps []AppReport) []string {
	var names []string
	for _, a := range apps {
		if a.Verdict == VerdictCulprit && len(names) < 3 {
			names = append(names, a.App.Name)
		}
	}
	return names
}

func usesUpdates(apps []AppReport) bool {
	return slices.ContainsFunc(apps, func(a AppReport) bool {
		return a.App.Key == AppKeyUpdates && a.Verdict != VerdictClear
	})
}

const AppKeyUpdates = "service:windows-update"

func weakSignal(link []model.LinkSample) bool {
	low, known := 0, 0
	for _, s := range link {
		if s.Signal == 0 {
			continue
		}
		known++
		if s.Signal < weakSignalPct {
			low++
		}
	}
	return known > 0 && low*3 > known
}

func AdviseSpeed(t model.SpeedTest, planDown float64) []Advice {
	var out []Advice
	wifi := t.Connection == model.AdapterWiFi
	if t.LossPct >= 2 {
		steps := []string{"Reinicie o roteador e repita o teste.", "Se a perda continuar, faça o diagnóstico completo para descobrir onde ela acontece."}
		out = append(out, Advice{ID: "loss", Title: "Há perda de pacotes", Why: Decimal(t.LossPct) + "% dos dados não chegaram.", Steps: steps})
	}
	if grade := BloatGrade(t.PingMS, max(t.LoadedDownMS, t.LoadedUpMS)); grade == "D" || grade == "F" {
		out = append(out, Advice{ID: "bloat", Title: "A internet trava quando alguém baixa ou envia arquivos",
			Why:   fmt.Sprintf("A resposta sobe de %s ms para %s ms com a conexão em uso.", Whole(t.PingMS), Whole(max(t.LoadedDownMS, t.LoadedUpMS))),
			Steps: []string{"No roteador, ligue o controle de banda (QoS ou SQM).", "Evite downloads grandes durante reuniões e jogos."}})
	}
	if planDown > 0 && t.DownMbps < planDown*0.7 {
		first := "Desligue downloads em outros aparelhos e repita o teste."
		if wifi {
			first = "Repita o teste com cabo de rede: o Wi-Fi reduz a velocidade."
		}
		out = append(out, Advice{ID: "plan", Title: "Velocidade abaixo do plano",
			Why:   fmt.Sprintf("Você recebeu %s%% do que contratou.", Whole(100*t.DownMbps/planDown)),
			Steps: []string{first, "Se continuar baixo, fale com a operadora."}})
	}
	return out
}
