package analysis

import "fmt"

const (
	LevelGood = "good"
	LevelFair = "fair"
	LevelBad  = "bad"
)

type Quality struct {
	Down       float64
	Up         float64
	Latency    float64
	P95        float64
	Jitter     float64
	LossPct    float64
	Outages    int
	KnownSpeed bool
}

type rule struct {
	fair   bool
	bad    bool
	reason string
}

func judge(good string, rules ...rule) (string, string) {
	for _, r := range rules {
		if r.bad {
			return LevelBad, r.reason
		}
	}
	for _, r := range rules {
		if r.fair {
			return LevelFair, r.reason
		}
	}
	return LevelGood, good
}

func Usages(q Quality) []Usage {
	speed := func(value, fair, bad float64, text string) rule {
		return rule{fair: q.KnownSpeed && value < fair, bad: q.KnownSpeed && value < bad, reason: fmt.Sprintf(text, Decimal(value))}
	}
	outage := func(fair, bad int) rule {
		return rule{fair: q.Outages >= fair, bad: q.Outages >= bad, reason: fmt.Sprintf("A internet caiu %s durante a medição.", Times(q.Outages))}
	}
	loss := func(fair, bad float64) rule {
		return rule{fair: q.LossPct >= fair, bad: q.LossPct >= bad, reason: fmt.Sprintf("%s%% dos dados se perderam no caminho.", Decimal(q.LossPct))}
	}
	delay := func(value, fair, bad float64) rule {
		return rule{fair: value >= fair, bad: value >= bad, reason: fmt.Sprintf("A resposta demorou até %s ms.", Whole(value))}
	}
	wobble := func(fair, bad float64) rule {
		return rule{fair: q.Jitter >= fair, bad: q.Jitter >= bad, reason: fmt.Sprintf("O tempo de resposta oscilou %s ms em média.", Whole(q.Jitter))}
	}
	build := func(id, title, good string, rules ...rule) Usage {
		level, reason := judge(good, rules...)
		return Usage{ID: id, Title: title, Level: level, Reason: reason}
	}
	return []Usage{
		build("browse", "Navegar e redes sociais", "Páginas e fotos abrem rápido.",
			speed(q.Down, 10, 3, "Download de %s Mbps deixa páginas lentas."), loss(3, 8), delay(q.P95, 250, 600), outage(2, 5)),
		build("video", "Filmes e séries em 4K", "Dá para assistir em 4K sem pausas.",
			speed(q.Down, 25, 8, "Download de %s Mbps não segura 4K."), loss(3, 8), outage(2, 5)),
		build("calls", "Chamadas de vídeo", "Voz e imagem sem cortes.",
			speed(q.Up, 4, 1.5, "Upload de %s Mbps corta a sua imagem."), loss(1, 3), delay(q.P95, 150, 300), wobble(20, 50), outage(1, 3)),
		build("games", "Jogos on-line", "Resposta rápida e estável.",
			loss(0.5, 2), delay(q.Latency, 60, 120), wobble(12, 30), outage(1, 3)),
		build("uploads", "Enviar arquivos e backups", "Envios terminam rápido.",
			speed(q.Up, 10, 3, "Upload de %s Mbps deixa envios demorados."), loss(3, 8), outage(2, 5)),
	}
}
