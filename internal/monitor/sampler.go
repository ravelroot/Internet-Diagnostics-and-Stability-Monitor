package monitor

import (
	"log/slog"
	"sync"
	"time"

	"sismo/internal/netinfo"
	"sismo/internal/traffic"
)

const (
	signalEvery  = 5
	adapterEvery = 30
)

type Tick struct {
	At     time.Time
	Down   float64
	Up     float64
	Signal int
	PerApp bool
	Usages []traffic.Usage
}

type Sampler struct {
	Network  netinfo.Source
	NewMeter func() (traffic.Meter, error)
	Interval time.Duration
	Log      *slog.Logger

	mutex     sync.Mutex
	listeners map[int]func(Tick)
	next      int
	stop      chan struct{}
	stopped   chan struct{}
}

func (s *Sampler) Subscribe(listener func(Tick)) func() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.listeners == nil {
		s.listeners = map[int]func(Tick){}
	}
	id := s.next
	s.next++
	s.listeners[id] = listener
	if len(s.listeners) == 1 {
		s.stop, s.stopped = make(chan struct{}), make(chan struct{})
		go s.loop(s.stop, s.stopped)
	}
	return sync.OnceFunc(func() { s.unsubscribe(id) })
}

func (s *Sampler) unsubscribe(id int) {
	s.mutex.Lock()
	delete(s.listeners, id)
	var stop, stopped chan struct{}
	if len(s.listeners) == 0 {
		stop, stopped = s.stop, s.stopped
	}
	s.mutex.Unlock()
	if stop != nil {
		close(stop)
		<-stopped
	}
}

func (s *Sampler) loop(stop, stopped chan struct{}) {
	defer close(stopped)
	meter, err := s.NewMeter()
	if err != nil {
		s.Log.Warn("consumo por programa indisponível", "erro", err)
	}
	if meter != nil {
		defer func() {
			if err := meter.Close(); err != nil {
				s.Log.Warn("encerrar leitura de rede", "erro", err)
			}
		}()
		meter.Snapshot()
		s.Log.Info("leitura de rede iniciada", "porPrograma", meter.PerApp())
	}
	link := linkReader{network: s.Network}
	link.refresh()
	ticker := time.NewTicker(s.Interval)
	defer ticker.Stop()
	for round := 0; ; round++ {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			s.publish(s.read(now, round, meter, &link))
		}
	}
}

func (s *Sampler) read(now time.Time, round int, meter traffic.Meter, link *linkReader) Tick {
	if round%adapterEvery == adapterEvery-1 {
		link.refresh()
	}
	if round%signalEvery == 0 {
		link.signal = s.Network.Signal()
	}
	t := Tick{At: now, Signal: link.signal}
	t.Down, t.Up = link.rates(now)
	if meter == nil {
		return t
	}
	t.Usages, t.PerApp = meter.Snapshot(), meter.PerApp()
	if t.PerApp {
		down, up := int64(0), int64(0)
		for _, u := range t.Usages {
			down += u.Down
			up += u.Up
		}
		seconds := s.Interval.Seconds()
		t.Down, t.Up = float64(down)*8/seconds, float64(up)*8/seconds
	}
	return t
}

func (s *Sampler) publish(t Tick) {
	s.mutex.Lock()
	listeners := make([]func(Tick), 0, len(s.listeners))
	for _, l := range s.listeners {
		listeners = append(listeners, l)
	}
	s.mutex.Unlock()
	for _, l := range listeners {
		l(t)
	}
}

type linkReader struct {
	network        netinfo.Source
	index          int
	received, sent uint64
	readAt         time.Time
	signal         int
}

func (l *linkReader) refresh() {
	a, err := l.network.Adapter()
	if err != nil || a.Index == l.index {
		return
	}
	l.index, l.readAt = a.Index, time.Time{}
}

func (l *linkReader) rates(now time.Time) (float64, float64) {
	received, sent, err := l.network.Counters(l.index)
	if err != nil {
		l.readAt = time.Time{}
		return 0, 0
	}
	elapsed := now.Sub(l.readAt).Seconds()
	known := !l.readAt.IsZero() && elapsed > 0 && received >= l.received && sent >= l.sent
	down, up := 0.0, 0.0
	if known {
		down, up = float64(received-l.received)*8/elapsed, float64(sent-l.sent)*8/elapsed
	}
	l.received, l.sent, l.readAt = received, sent, now
	return down, up
}
