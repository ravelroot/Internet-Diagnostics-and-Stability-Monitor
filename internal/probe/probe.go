package probe

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"time"

	"sismo/internal/model"
)

var ErrTimeout = errors.New("sem resposta")

type Reply struct {
	From    netip.Addr
	RTT     time.Duration
	Expired bool
}

type Pinger interface {
	Ping(ctx context.Context, address netip.Addr, ttl int, timeout time.Duration) (Reply, error)
}

const (
	maxHops    = 8
	hopTimeout = 700 * time.Millisecond
)

func Milliseconds(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func Targets(ctx context.Context, p Pinger, gateway string) []model.Target {
	internet := []model.Target{
		{Kind: model.TargetInternet, Address: "1.1.1.1", Label: "Cloudflare"},
		{Kind: model.TargetInternet, Address: "8.8.8.8", Label: "Google"},
	}
	var out []model.Target
	gatewayAddress, err := netip.ParseAddr(gateway)
	if err == nil && gatewayAddress.Is4() {
		out = append(out, model.Target{Kind: model.TargetGateway, Address: gatewayAddress.String(), Label: "Roteador"})
	}
	if hop, ok := firstProviderHop(ctx, p, gatewayAddress); ok {
		out = append(out, model.Target{Kind: model.TargetISP, Address: hop.String(), Label: "Operadora"})
	}
	return append(out, internet...)
}

func firstProviderHop(ctx context.Context, p Pinger, gateway netip.Addr) (netip.Addr, bool) {
	destination := netip.MustParseAddr("1.1.1.1")
	for ttl := 2; ttl <= maxHops && ctx.Err() == nil; ttl++ {
		reply, err := p.Ping(ctx, destination, ttl, hopTimeout)
		if err != nil {
			continue
		}
		if !reply.Expired || reply.From == destination {
			return netip.Addr{}, false
		}
		if reply.From == gateway || isHomeAddress(reply.From) {
			continue
		}
		if direct, err := p.Ping(ctx, reply.From, 0, hopTimeout); err == nil && !direct.Expired {
			return reply.From, true
		}
	}
	return netip.Addr{}, false
}

func isHomeAddress(a netip.Addr) bool {
	return netip.MustParsePrefix("192.168.0.0/16").Contains(a)
}

type Resolver struct {
	Server netip.AddrPort
}

const portDNS = 53

func NewResolver(server string) (Resolver, error) {
	address, err := netip.ParseAddr(server)
	return Resolver{netip.AddrPortFrom(address, portDNS)}, err
}

func (r Resolver) Query(ctx context.Context, timeout time.Duration) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "udp", r.Server.String())
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, err
	}
	query, id := buildQuery("www.microsoft.com")
	started := time.Now()
	if _, err := conn.Write(query); err != nil {
		return 0, err
	}
	answer := make([]byte, 1500)
	for {
		n, err := conn.Read(answer)
		if err != nil {
			return 0, errors.Join(ErrTimeout, err)
		}
		if n < 12 || binary.BigEndian.Uint16(answer) != id || answer[2]&0x80 == 0 {
			continue
		}
		if code := answer[3] & 0x0f; code != 0 {
			return 0, errors.New("o servidor de nomes recusou a consulta")
		}
		return time.Since(started), nil
	}
}

func buildQuery(host string) ([]byte, uint16) {
	var raw [2]byte
	_, _ = rand.Read(raw[:])
	id := binary.BigEndian.Uint16(raw[:])
	packet := binary.BigEndian.AppendUint16(nil, id)
	packet = append(packet, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0)
	start := 0
	for i := 0; i <= len(host); i++ {
		if i < len(host) && host[i] != '.' {
			continue
		}
		packet = append(packet, byte(i-start))
		packet = append(packet, host[start:i]...)
		start = i + 1
	}
	return append(packet, 0, 0, 1, 0, 1), id
}

type Burst struct {
	Median  float64
	Jitter  float64
	LossPct float64
	Samples []float64
}
