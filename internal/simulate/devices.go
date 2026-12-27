package simulate

import (
	"context"
	"math"
	"net/netip"
	"sync"
	"time"

	"sismo/internal/model"
	"sismo/internal/probe"
	"sismo/internal/speedtest"
	"sismo/internal/traffic"
)

type World struct {
	Scene  Scene
	Second time.Duration

	mutex   sync.Mutex
	started time.Time
}

func (w *World) Restart() {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.started = time.Now()
}

func (w *World) now() int {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if w.started.IsZero() {
		w.started = time.Now()
	}
	return int(time.Since(w.started) / w.Second)
}

func (w *World) State() State { return w.Scene.At(w.now()) }

func (w *World) Adapter() (model.Adapter, error) { return Adapter(), nil }

func (w *World) Counters(int) (uint64, uint64, error) { return 0, 0, nil }

func (w *World) Signal() int { return w.State().Signal }

func (w *World) Ping(ctx context.Context, address netip.Addr, ttl int, _ time.Duration) (probe.Reply, error) {
	targets := Targets()
	if ttl == 2 {
		return probe.Reply{From: netip.MustParseAddr(targets[1].Address), Expired: true}, nil
	}
	st := w.State()
	values := append([]float64{st.Gateway, st.ISP}, st.Internet...)
	value := st.Internet[0]
	for i, t := range targets {
		if t.Address == address.String() {
			value = values[i]
		}
	}
	if math.IsNaN(value) || ctx.Err() != nil {
		return probe.Reply{}, probe.ErrTimeout
	}
	return probe.Reply{From: address, RTT: time.Duration(value * float64(time.Millisecond))}, nil
}

func (w *World) Query(context.Context, string, time.Duration) (time.Duration, error) {
	if v := w.State().DNS; !math.IsNaN(v) {
		return time.Duration(v * float64(time.Millisecond)), nil
	}
	return 0, probe.ErrTimeout
}

func (w *World) NewMeter() (traffic.Meter, error) { return &meter{world: w, last: w.now()}, nil }

type meter struct {
	world *World
	last  int
}

func (*meter) PerApp() bool { return true }

func (*meter) Close() error { return nil }

func (m *meter) Snapshot() []traffic.Usage {
	now := m.world.now()
	from := max(m.last+1, now-3)
	m.last = now
	var out []traffic.Usage
	for i, a := range Apps {
		u := traffic.Usage{App: a, PID: uint32(1000 + 4*i), Connections: 1 + i%4}
		for s := from; s <= now; s++ {
			rate := m.world.Scene.At(s).Rates[i]
			u.Down += int64(rate.Down * 1e6 / 8)
			u.Up += int64(rate.Up * 1e6 / 8)
			u.Retransmits += rate.Retransmits
		}
		out = append(out, u)
	}
	return out
}

func (w *World) Run(ctx context.Context, o speedtest.Options, report func(speedtest.Progress)) (model.SpeedTest, error) {
	result := model.SpeedTest{StartedAt: time.Now(), Provider: "cloudflare", Server: "Cloudflare", Location: "Rio de Janeiro", ISP: "Operadora Exemplo",
		Connection: o.Connection, Mode: o.Mode, PingMS: 11, JitterMS: 1.8, DownMbps: w.Scene.DownMbps, UpMbps: w.Scene.UpMbps, LoadedDownMS: 48, LoadedUpMS: 96, BytesUsed: 612_000_000}
	if result.Mode == "" {
		result.Mode = speedtest.ModeMulti
	}
	base := speedtest.Progress{Server: result.Server, Location: result.Location, ISP: result.ISP, Address: "192.0.2.24"}
	const steps = 40
	for _, phase := range []struct {
		name string
		mbps float64
		ping float64
	}{{speedtest.PhasePing, 0, 11}, {speedtest.PhaseDownload, result.DownMbps, 48}, {speedtest.PhaseUpload, result.UpMbps, 96}} {
		for i := range steps {
			step := base
			step.Phase, step.Fraction = phase.name, float64(i+1)/steps
			step.Ping = phase.ping + 3*math.Sin(float64(i))
			step.Mbps = phase.mbps * math.Min(1, float64(i+2)/9) * (0.97 + 0.03*math.Sin(float64(i)/2))
			report(step)
			select {
			case <-ctx.Done():
				return result, speedtest.ErrCanceled
			case <-time.After(w.pace()):
			}
		}
	}
	base.Phase, base.Fraction = speedtest.PhaseDone, 1
	report(base)
	return result, nil
}

func (w *World) pace() time.Duration {
	if w.Second < 50*time.Millisecond {
		return w.Second / 8
	}
	return w.Second / 10
}

type Shell struct{}

func (Shell) Run(ctx context.Context, _ string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(900 * time.Millisecond):
		return `{"index":12,"servers":[],"ac":0,"dc":2,"created":true}`, nil
	}
}
