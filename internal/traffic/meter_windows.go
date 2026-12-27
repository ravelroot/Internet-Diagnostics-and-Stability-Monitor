package traffic

import "os"

type meter struct {
	counter  *etwCounter
	identify *identifier
	own      uint32
}

func NewMeter() (Meter, error) {
	m := &meter{identify: newIdentifier(), own: uint32(os.Getpid())}
	counter, err := startCounter()
	if err != nil {
		return m, err
	}
	m.counter = counter
	return m, nil
}

func (m *meter) PerApp() bool { return m.counter != nil }

func (m *meter) Snapshot() []Usage {
	open := connections()
	var bytes map[uint32]*counters
	if m.counter != nil {
		bytes = m.counter.take()
	}
	active := make(map[uint32]bool, len(open)+len(bytes))
	for pid := range open {
		active[pid] = true
	}
	for pid := range bytes {
		active[pid] = true
	}
	items := make([]Usage, 0, len(active))
	for pid := range active {
		if pid == m.own || pid == 0 && bytes[pid] == nil {
			continue
		}
		u := Usage{App: m.identify.app(pid), PID: pid, Connections: open[pid]}
		if c := bytes[pid]; c != nil {
			u.Down, u.Up, u.Local, u.Retransmits = c.down, c.up, c.local, c.retransmits
		}
		items = append(items, u)
	}
	m.identify.forget(active)
	return merge(items)
}

func (m *meter) Close() error {
	if m.counter == nil {
		return nil
	}
	return m.counter.close()
}
