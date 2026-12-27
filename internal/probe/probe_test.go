package probe

import (
	"context"
	"math"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"sismo/internal/model"
)

type fakePinger struct {
	hops   map[int]netip.Addr
	silent map[netip.Addr]bool
}

func (f fakePinger) Ping(_ context.Context, address netip.Addr, ttl int, _ time.Duration) (Reply, error) {
	if ttl == 0 {
		if f.silent[address] {
			return Reply{}, ErrTimeout
		}
		return Reply{From: address, RTT: time.Millisecond}, nil
	}
	hop, ok := f.hops[ttl]
	if !ok {
		return Reply{}, ErrTimeout
	}
	return Reply{From: hop, Expired: hop != address}, nil
}

func TestTargetsFindTheProvider(t *testing.T) {
	gateway := netip.MustParseAddr("192.168.0.1")
	second := netip.MustParseAddr("192.168.100.1")
	silent := netip.MustParseAddr("100.64.0.1")
	provider := netip.MustParseAddr("203.0.113.9")
	p := fakePinger{hops: map[int]netip.Addr{2: second, 3: silent, 4: provider, 5: netip.MustParseAddr("1.1.1.1")}, silent: map[netip.Addr]bool{silent: true}}
	targets := Targets(t.Context(), p, gateway.String())
	if len(targets) != 4 || targets[1].Kind != model.TargetISP || targets[1].Address != provider.String() {
		t.Fatalf("alvos: %+v", targets)
	}
}

func TestTargetsWithoutGatewayOrProvider(t *testing.T) {
	targets := Targets(t.Context(), fakePinger{hops: map[int]netip.Addr{2: netip.MustParseAddr("1.1.1.1")}}, "")
	if len(targets) != 2 || targets[0].Kind != model.TargetInternet {
		t.Fatalf("alvos: %+v", targets)
	}
}

func TestQueryFormat(t *testing.T) {
	packet, _ := buildQuery("www.microsoft.com")
	want := "\x03www\x09microsoft\x03com\x00\x00\x01\x00\x01"
	if got := string(packet[12:]); got != want {
		t.Fatalf("obtive %q", got)
	}
}

func TestResolver(t *testing.T) {
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer server.Close()
	var code atomic.Uint32
	go func() {
		packet := make([]byte, 512)
		for {
			n, from, err := server.ReadFrom(packet)
			if err != nil {
				return
			}
			forged := append([]byte{packet[0] ^ 0xff, packet[1]}, packet[2:n]...)
			forged[2] |= 0x80
			_, _ = server.WriteTo(forged, from)
			packet[2] |= 0x80
			packet[3] = byte(code.Load())
			_, _ = server.WriteTo(packet[:n], from)
		}
	}()
	r := Resolver{Server: netip.MustParseAddrPort(server.LocalAddr().String())}
	if _, err := r.Query(t.Context(), time.Second); err != nil {
		t.Fatal(err)
	}
	code.Store(2)
	if _, err := r.Query(t.Context(), time.Second); err == nil {
		t.Fatal("aceitou resposta com erro")
	}
	server.Close()
	if _, err := r.Query(t.Context(), 50*time.Millisecond); err == nil {
		t.Fatal("esperava erro sem servidor")
	}
	if _, err := NewResolver("servidor"); err == nil {
		t.Fatal("aceitou endereço inválido")
	}
}

func TestSummarize(t *testing.T) {
	b := Summarize([]float64{10, 12, math.NaN(), 11})
	if b.LossPct != 25 || b.Median != 11 || b.Jitter != 2 {
		t.Fatalf("%+v", b)
	}
	if empty := Summarize(nil); empty.LossPct != 0 || empty.Median != 0 {
		t.Fatalf("%+v", empty)
	}
}

func TestMeasureStopsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	b := Measure(ctx, func(context.Context) (time.Duration, error) { return time.Millisecond, nil }, 1000, 5*time.Millisecond, nil)
	if len(b.Samples) == 0 || len(b.Samples) > 20 {
		t.Fatalf("%d amostras", len(b.Samples))
	}
}
