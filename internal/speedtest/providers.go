package speedtest

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	downloadChunk   = 25_000_000
	uploadChunk     = 10_000_000
	metadataLimit   = 256 << 10
	metadataTimeout = 6 * time.Second
	candidateLimit  = 1500 * time.Millisecond
)

var noiseBlock = func() []byte {
	block := make([]byte, 1<<20)
	source := rand.NewPCG(rand.Uint64(), rand.Uint64())
	for i := 0; i < len(block); i += 8 {
		v := source.Uint64()
		for j := range 8 {
			block[i+j] = byte(v >> (8 * j))
		}
	}
	return block
}()

type noise struct{}

func (noise) Read(p []byte) (int, error) { return copy(p, noiseBlock), nil }

func fetch(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, metadataLimit))
}

type Cloudflare struct {
	Base     string
	Resolver textResolver
}

const cloudflareBase = "https://speed.cloudflare.com"

func (Cloudflare) ID() string { return "cloudflare" }

func (c Cloudflare) base() string {
	if c.Base != "" {
		return c.Base
	}
	return cloudflareBase
}

func (c Cloudflare) Find(ctx context.Context, client *http.Client) (Endpoint, error) {
	base, err := url.Parse(c.base())
	if err != nil {
		return Endpoint{}, err
	}
	raw, err := fetch(ctx, client, base.String()+"/cdn-cgi/trace")
	if err != nil {
		return Endpoint{}, fmt.Errorf("localizar servidor: %w", err)
	}
	info := parseTrace(string(raw))
	end := Endpoint{
		Provider: c.ID(), Name: "Cloudflare", Host: base.Hostname(), Address: info["ip"], Location: colocation(info["colo"]),
		DownloadURL: func(n int64) string { return fmt.Sprintf("%s/__down?bytes=%d", base, n) },
		UploadURL:   func(n int64) string { return fmt.Sprintf("%s/__up?bytes=%d", base, n) },
	}
	end.ISP, _ = LookupProvider(ctx, c.resolver(), info["ip"])
	return end, nil
}

func (c Cloudflare) resolver() textResolver {
	if c.Resolver != nil {
		return c.Resolver
	}
	return net.DefaultResolver
}

func parseTrace(text string) map[string]string {
	out := map[string]string{}
	scan := bufio.NewScanner(strings.NewReader(text))
	for scan.Scan() {
		if key, value, ok := strings.Cut(scan.Text(), "="); ok {
			out[key] = value
		}
	}
	return out
}

type textResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

func LookupProvider(ctx context.Context, resolver textResolver, address string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return "", err
	}
	origin, err := resolver.LookupTXT(ctx, originName(ip))
	if err != nil || len(origin) == 0 {
		return "", errors.Join(errors.New("operadora não identificada"), err)
	}
	number, _, _ := strings.Cut(strings.TrimSpace(origin[0]), " ")
	details, err := resolver.LookupTXT(ctx, "AS"+number+".asn.cymru.com")
	if err != nil || len(details) == 0 {
		return "", errors.Join(errors.New("operadora não identificada"), err)
	}
	fields := strings.Split(details[0], "|")
	return tidyProvider(fields[len(fields)-1]), nil
}

func originName(ip netip.Addr) string {
	if ip.Is4() {
		b := ip.As4()
		return fmt.Sprintf("%d.%d.%d.%d.origin.asn.cymru.com", b[3], b[2], b[1], b[0])
	}
	digits := strings.ReplaceAll(ip.StringExpanded(), ":", "")
	parts := strings.Split(digits, "")
	slices.Reverse(parts)
	return strings.Join(parts, ".") + ".origin6.asn.cymru.com"
}

func tidyProvider(name string) string {
	name = strings.TrimSpace(name)
	if head, country, ok := strings.Cut(name, ", "); ok && len(country) == 2 {
		name = head
	}
	if code, rest, ok := strings.Cut(name, " - "); ok && code == strings.ToUpper(code) {
		name = rest
	}
	return strings.TrimSpace(name)
}

var colocations = map[string]string{
	"GIG": "Rio de Janeiro", "GRU": "São Paulo", "BSB": "Brasília", "CNF": "Belo Horizonte", "CWB": "Curitiba", "FLN": "Florianópolis",
	"FOR": "Fortaleza", "GYN": "Goiânia", "ITJ": "Itajaí", "JOI": "Joinville", "MAO": "Manaus", "POA": "Porto Alegre", "REC": "Recife",
	"RAO": "Ribeirão Preto", "SSA": "Salvador", "SJP": "São José do Rio Preto", "SJK": "São José dos Campos", "SOD": "Sorocaba", "UDI": "Uberlândia",
	"VCP": "Campinas", "VIX": "Vitória", "BEL": "Belém", "CGB": "Cuiabá", "CFC": "Caçador", "NVT": "Navegantes", "PMW": "Palmas", "BNU": "Blumenau",
	"ARU": "Araçatuba", "XAP": "Chapecó", "CAW": "Campos dos Goytacazes", "AMS": "Amsterdã", "ATL": "Atlanta", "BOG": "Bogotá", "DFW": "Dallas",
	"EWR": "Newark", "EZE": "Buenos Aires", "IAD": "Washington", "LAX": "Los Angeles", "LHR": "Londres", "LIS": "Lisboa", "MAD": "Madri",
	"MIA": "Miami", "ORD": "Chicago", "SCL": "Santiago", "ASU": "Assunção", "MVD": "Montevidéu", "LIM": "Lima", "FRA": "Frankfurt", "CDG": "Paris",
}

func colocation(code string) string {
	if city, ok := colocations[code]; ok {
		return city
	}
	return code
}

type LibreSpeed struct{ List string }

const libreSpeedList = "https://librespeed.org/backend-servers/servers.php"

func (LibreSpeed) ID() string { return "librespeed" }

type libreServer struct {
	Name     string `json:"name"`
	Server   string `json:"server"`
	Download string `json:"dlURL"`
	Upload   string `json:"ulURL"`
	Ping     string `json:"pingURL"`
	Sponsor  string `json:"sponsorName"`
}

func (l LibreSpeed) Find(ctx context.Context, client *http.Client) (Endpoint, error) {
	list := l.List
	if list == "" {
		list = libreSpeedList
	}
	raw, err := fetch(ctx, client, list)
	if err != nil {
		return Endpoint{}, fmt.Errorf("lista de servidores: %w", err)
	}
	var servers []libreServer
	if err := json.Unmarshal(raw, &servers); err != nil {
		return Endpoint{}, fmt.Errorf("lista de servidores: %w", err)
	}
	best, base, err := nearest(ctx, client, servers)
	if err != nil {
		return Endpoint{}, err
	}
	name := best.Sponsor
	if name == "" {
		name = "LibreSpeed"
	}
	return Endpoint{
		Provider: l.ID(), Name: name, Location: best.Name, Host: base.Hostname(),
		DownloadURL: func(n int64) string {
			return base.JoinPath(best.Download).String() + fmt.Sprintf("?ckSize=%d&r=%d", n/1_048_576, rand.Uint32())
		},
		UploadURL: func(int64) string { return base.JoinPath(best.Upload).String() + fmt.Sprintf("?r=%d", rand.Uint32()) },
	}, nil
}

func nearest(ctx context.Context, client *http.Client, servers []libreServer) (libreServer, *url.URL, error) {
	type candidate struct {
		server libreServer
		base   *url.URL
		took   time.Duration
	}
	ctx, cancel := context.WithTimeout(ctx, 2*candidateLimit)
	defer cancel()
	var (
		mutex sync.Mutex
		found []candidate
		group sync.WaitGroup
	)
	for _, s := range servers {
		address := s.Server
		if strings.HasPrefix(address, "//") {
			address = "https:" + address
		}
		base, err := url.Parse(address)
		if err != nil || base.Scheme != "https" || base.Hostname() == "" {
			continue
		}
		group.Go(func() {
			target := base.JoinPath(s.Ping).String()
			if _, err := fetch(ctx, client, target); err != nil {
				return
			}
			started := time.Now()
			if _, err := fetch(ctx, client, target); err != nil {
				return
			}
			mutex.Lock()
			defer mutex.Unlock()
			found = append(found, candidate{s, base, time.Since(started)})
		})
	}
	group.Wait()
	if len(found) == 0 {
		return libreServer{}, nil, errors.New("nenhum servidor da lista respondeu")
	}
	best := slices.MinFunc(found, func(a, b candidate) int { return int(a.took - b.took) })
	return best.server, best.base, nil
}
