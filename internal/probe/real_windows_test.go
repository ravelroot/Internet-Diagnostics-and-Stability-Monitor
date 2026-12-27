package probe

import (
	"net/netip"
	"os"
	"testing"
	"time"
)

func TestRealPing(t *testing.T) {
	if os.Getenv("SISMO_TESTE_REAL") == "" {
		t.Skip("defina SISMO_TESTE_REAL=1 num Windows de verdade")
	}
	p, err := NewPinger()
	if err != nil {
		t.Fatal(err)
	}
	reply, err := p.Ping(t.Context(), netip.MustParseAddr("127.0.0.1"), 0, time.Second)
	if err != nil || reply.From != netip.MustParseAddr("127.0.0.1") || reply.RTT <= 0 {
		t.Fatalf("%+v %v", reply, err)
	}
	if _, err := p.Ping(t.Context(), netip.MustParseAddr("192.0.2.1"), 0, 300*time.Millisecond); err == nil {
		t.Fatal("endereço reservado respondeu")
	}
}
