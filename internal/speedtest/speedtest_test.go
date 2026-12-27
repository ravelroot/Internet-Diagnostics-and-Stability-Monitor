package speedtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fakeCloudflare(t *testing.T, status int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cdn-cgi/trace", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ip=192.0.2.7\ncolo=GIG\nloc=BR\n") })
	mux.HandleFunc("GET /__down", func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		n, _ := strconv.ParseInt(r.URL.Query().Get("bytes"), 10, 64)
		_, _ = io.CopyN(w, noise{}, n)
	})
	mux.HandleFunc("POST /__up", func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestFullRunAgainstLocalServer(t *testing.T) {
	server := fakeCloudflare(t, http.StatusOK)
	runner := &Runner{Providers: []Provider{Cloudflare{Base: server.URL, Resolver: exampleNetwork}}, Client: newClient("teste")}
	phases := map[string]bool{}
	var updates int
	result, err := runner.Run(t.Context(), Options{Seconds: 3}, func(p Progress) { phases[p.Phase] = true; updates++ })
	if err != nil {
		t.Fatal(err)
	}
	if result.DownMbps <= 0 || result.UpMbps <= 0 || result.BytesUsed == 0 {
		t.Fatalf("resultado vazio: %+v", result)
	}
	if result.Location != "Rio de Janeiro" || result.ISP != "Operadora Exemplo S.A." {
		t.Fatalf("servidor: %+v", result)
	}
	for _, p := range []string{PhaseServer, PhasePing, PhaseDownload, PhaseUpload, PhaseDone} {
		if !phases[p] && p != PhasePing {
			t.Errorf("fase %s não foi informada", p)
		}
	}
	if updates < 10 {
		t.Errorf("só %d atualizações", updates)
	}
}

func TestRefusedServerFailsFast(t *testing.T) {
	server := fakeCloudflare(t, http.StatusTooManyRequests)
	runner := &Runner{Providers: []Provider{Cloudflare{Base: server.URL, Resolver: exampleNetwork}}, Client: newClient("teste")}
	started := time.Now()
	_, err := runner.Run(t.Context(), Options{Seconds: 20}, func(Progress) {})
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, errRefused) {
		t.Fatalf("erro inesperado: %v", err)
	}
	if time.Since(started) > 10*time.Second {
		t.Fatal("demorou para desistir")
	}
}

func TestCancel(t *testing.T) {
	server := fakeCloudflare(t, http.StatusOK)
	runner := &Runner{Providers: []Provider{Cloudflare{Base: server.URL, Resolver: exampleNetwork}}, Client: newClient("teste")}
	ctx, cancel := context.WithCancel(t.Context())
	_, err := runner.Run(ctx, Options{Seconds: 20}, func(p Progress) {
		if p.Phase == PhaseDownload {
			cancel()
		}
	})
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("erro inesperado: %v", err)
	}
}

func TestThroughputIgnoresOutliers(t *testing.T) {
	samples := make([]float64, 40)
	for i := range samples {
		samples[i] = 100
	}
	samples[0], samples[1], samples[2], samples[39] = 0, 5, 10, 900
	if got := Throughput(samples); got != 100 {
		t.Fatalf("obtive %.1f", got)
	}
	if Throughput(nil) != 0 {
		t.Fatal("amostra vazia deveria dar zero")
	}
}

type fakeTXT map[string]string

func (f fakeTXT) LookupTXT(_ context.Context, name string) ([]string, error) {
	if v, ok := f[name]; ok {
		return []string{v}, nil
	}
	return nil, errors.New("não existe")
}

var exampleNetwork = fakeTXT{
	"7.2.0.192.origin.asn.cymru.com": "64500 | 192.0.2.0/24 | BR | lacnic | 2010-01-01",
	"AS64500.asn.cymru.com":          "64500 | BR | lacnic | 2010-01-01 | OPEX - Operadora Exemplo S.A., BR",
}

func TestLookupProvider(t *testing.T) {
	name, err := LookupProvider(t.Context(), exampleNetwork, "192.0.2.7")
	if err != nil || name != "Operadora Exemplo S.A." {
		t.Fatalf("%q %v", name, err)
	}
	if _, err := LookupProvider(t.Context(), exampleNetwork, "não é ip"); err == nil {
		t.Fatal("aceitou endereço inválido")
	}
	v6 := originName(netip.MustParseAddr("2001:db8::1"))
	if !strings.HasPrefix(v6, "1.0.0.0.") || !strings.HasSuffix(v6, "8.b.d.0.1.0.0.2.origin6.asn.cymru.com") {
		t.Fatalf("nome IPv6: %s", v6)
	}
}

func TestLibreSpeedPicksReachableHTTPSServer(t *testing.T) {
	backend := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer backend.Close()
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]libreServer{
			{Name: "Inseguro", Server: "http://192.0.2.1/", Ping: "empty.php"},
			{Name: "Rio de Janeiro", Server: backend.URL, Download: "garbage.php", Upload: "empty.php", Ping: "empty.php", Sponsor: "Exemplo"},
		})
	}))
	defer list.Close()
	end, err := LibreSpeed{List: list.URL}.Find(t.Context(), backend.Client())
	if err != nil || end.Location != "Rio de Janeiro" || !strings.Contains(end.DownloadURL(25_000_000), "garbage.php?ckSize=23") {
		t.Fatalf("%+v %v", end, err)
	}
}
