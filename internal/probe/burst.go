package probe

import (
	"context"
	"math"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"sismo/internal/analysis"
)

type Echo func(ctx context.Context) (time.Duration, error)

func EchoTo(p Pinger, address netip.Addr, timeout time.Duration) Echo {
	return func(ctx context.Context) (time.Duration, error) {
		reply, err := p.Ping(ctx, address, 0, timeout)
		return reply.RTT, err
	}
}

func ConnectTo(host string, timeout time.Duration) Echo {
	return func(ctx context.Context) (time.Duration, error) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		var dialer net.Dialer
		started := time.Now()
		conn, err := dialer.DialContext(ctx, "tcp", host)
		if err != nil {
			return 0, err
		}
		elapsed := time.Since(started)
		return elapsed, conn.Close()
	}
}

func Measure(ctx context.Context, echo Echo, count int, interval time.Duration, onSample func(float64)) Burst {
	results := make([]float64, count)
	for i := range results {
		results[i] = math.NaN()
	}
	sent := 0
	var group sync.WaitGroup
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for i := range count {
		if ctx.Err() != nil {
			break
		}
		sent++
		group.Go(func() {
			elapsed, err := echo(ctx)
			if err != nil {
				return
			}
			results[i] = Milliseconds(elapsed)
			if onSample != nil {
				onSample(results[i])
			}
		})
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	group.Wait()
	return Summarize(results[:sent])
}

func Summarize(results []float64) Burst {
	b := Burst{Samples: results, Jitter: analysis.Jitter(results)}
	var ok []float64
	for _, v := range results {
		if !math.IsNaN(v) {
			ok = append(ok, v)
		}
	}
	if len(results) > 0 {
		b.LossPct = 100 * float64(len(results)-len(ok)) / float64(len(results))
	}
	if len(ok) > 0 {
		slices.Sort(ok)
		b.Median = ok[len(ok)/2]
	}
	return b
}
