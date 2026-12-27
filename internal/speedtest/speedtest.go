package speedtest

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync/atomic"
	"time"

	"sismo/internal/model"
	"sismo/internal/probe"
)

const (
	ModeMulti  = "multi"
	ModeSingle = "single"

	PhaseServer   = "server"
	PhasePing     = "ping"
	PhaseDownload = "download"
	PhaseUpload   = "upload"
	PhaseDone     = "done"

	parallelConnections = 6
	sampleInterval      = 200 * time.Millisecond
	warmUp              = 1800 * time.Millisecond
	loadedPingInterval  = 250 * time.Millisecond
	loadedPingTimeout   = 1500 * time.Millisecond
	idlePings           = 40
	idlePingInterval    = 75 * time.Millisecond
	idlePingTimeout     = time.Second
	trimLow             = 0.2
	trimHigh            = 0.05
	retryPause          = 300 * time.Millisecond
	maxFailures         = 4
)

var (
	ErrCanceled    = errors.New("teste cancelado")
	ErrUnavailable = errors.New("nenhum servidor de teste respondeu")
	errRefused     = errors.New("o servidor recusou o teste")
)

type Options struct {
	Mode       string
	Provider   string
	Seconds    int
	Connection string
	Idle       bool
}

type Progress struct {
	Phase    string  `json:"phase"`
	Fraction float64 `json:"fraction"`
	Mbps     float64 `json:"mbps"`
	Ping     float64 `json:"ping"`
	Server   string  `json:"server"`
	Location string  `json:"location"`
	ISP      string  `json:"isp"`
	Address  string  `json:"address"`
}

type Endpoint struct {
	Provider    string
	Name        string
	Location    string
	ISP         string
	Address     string
	Host        string
	DownloadURL func(bytes int64) string
	UploadURL   func(bytes int64) string
}

type Provider interface {
	ID() string
	Find(ctx context.Context, client *http.Client) (Endpoint, error)
}

type Runner struct {
	Providers []Provider
	Pinger    probe.Pinger
	Client    *http.Client
}

func NewRunner(p probe.Pinger, version string) *Runner {
	return &Runner{Providers: []Provider{Cloudflare{}, LibreSpeed{}}, Pinger: p, Client: newClient(version)}
}

type agent struct {
	base  http.RoundTripper
	value string
}

func (a agent) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", a.value)
	return a.base.RoundTrip(r)
}

func newClient(version string) *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConnsPerHost:   parallelConnections + 2,
		DisableCompression:    true,
		WriteBufferSize:       128 << 10,
		ReadBufferSize:        128 << 10,
	}
	return &http.Client{Transport: agent{base: transport, value: "Sismo/" + version}}
}

func (r *Runner) Run(ctx context.Context, o Options, report func(Progress)) (model.SpeedTest, error) {
	defer r.Client.CloseIdleConnections()
	var failure error
	for _, p := range r.Providers {
		if o.Provider != "" && o.Provider != p.ID() {
			continue
		}
		result, err := r.runWith(ctx, p, o, report)
		if err == nil {
			return result, nil
		}
		if ctx.Err() != nil {
			return model.SpeedTest{}, ErrCanceled
		}
		failure = errors.Join(failure, fmt.Errorf("%s: %w", p.ID(), err))
	}
	return model.SpeedTest{}, errors.Join(ErrUnavailable, failure)
}

func (r *Runner) runWith(ctx context.Context, p Provider, o Options, report func(Progress)) (model.SpeedTest, error) {
	result := model.SpeedTest{StartedAt: time.Now(), Provider: p.ID(), Mode: o.Mode, Connection: o.Connection}
	if result.Mode != ModeSingle {
		result.Mode = ModeMulti
	}
	report(Progress{Phase: PhaseServer})
	end, err := p.Find(ctx, r.Client)
	if err != nil {
		return result, err
	}
	result.Server, result.Location, result.ISP = end.Name, end.Location, end.ISP
	about := Progress{Server: end.Name, Location: end.Location, ISP: end.ISP, Address: end.Address}
	echo := r.echo(ctx, end)

	about.Phase = PhasePing
	report(about)
	done := atomic.Int32{}
	idle := probe.Measure(ctx, echo, idlePings, idlePingInterval, func(ms float64) {
		step := about
		step.Ping, step.Fraction = ms, float64(done.Add(1))/idlePings
		report(step)
	})
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	result.PingMS, result.JitterMS, result.LossPct = idle.Median, idle.Jitter, idle.LossPct

	seconds := time.Duration(o.Seconds) * time.Second
	if seconds <= 0 {
		seconds = 10 * time.Second
	}
	phase := func(name string, transfer func(context.Context, *atomic.Int64) error) (float64, float64, error) {
		step := about
		step.Phase = name
		return r.load(ctx, seconds, connections(result.Mode), echo, transfer, func(fraction, mbps, ping float64) {
			step.Fraction, step.Mbps, step.Ping = fraction, mbps, ping
			report(step)
		}, &result.BytesUsed)
	}
	if result.DownMbps, result.LoadedDownMS, err = phase(PhaseDownload, r.download(end)); err != nil {
		return result, err
	}
	if result.UpMbps, result.LoadedUpMS, err = phase(PhaseUpload, r.upload(end)); err != nil {
		return result, err
	}
	about.Phase, about.Fraction = PhaseDone, 1
	report(about)
	return result, nil
}

func connections(mode string) int {
	if mode == ModeSingle {
		return 1
	}
	return parallelConnections
}

func (r *Runner) echo(ctx context.Context, end Endpoint) probe.Echo {
	fallback := probe.ConnectTo(net.JoinHostPort(end.Host, "443"), idlePingTimeout)
	if r.Pinger == nil {
		return fallback
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", end.Host)
	if err != nil || len(addresses) == 0 {
		return fallback
	}
	address := addresses[0].Unmap()
	if !address.IsValid() || address == (netip.Addr{}) {
		return fallback
	}
	icmp := probe.EchoTo(r.Pinger, address, loadedPingTimeout)
	for range 3 {
		if _, err := icmp(ctx); err == nil {
			return icmp
		}
	}
	return fallback
}

func (r *Runner) load(ctx context.Context, length time.Duration, workers int, echo probe.Echo, transfer func(context.Context, *atomic.Int64) error,
	report func(fraction, mbps, ping float64), used *int64) (float64, float64, error) {
	ctx, cancel := context.WithTimeout(ctx, length)
	defer cancel()
	var moved atomic.Int64
	failures := make(chan error, workers)
	for range workers {
		go func() { failures <- repeat(ctx, func() error { return transfer(ctx, &moved) }) }()
	}
	var lastPing atomic.Uint64
	pings := make(chan probe.Burst, 1)
	go func() {
		pings <- probe.Measure(ctx, echo, int(length/loadedPingInterval), loadedPingInterval, func(ms float64) { lastPing.Store(math.Float64bits(ms)) })
	}()
	var samples []float64
	started, previousAt, previous := time.Now(), time.Now(), int64(0)
	ticker := time.NewTicker(sampleInterval)
	defer ticker.Stop()
	running := workers
	var failure error
	for running > 0 {
		select {
		case err := <-failures:
			running--
			failure = errors.Join(failure, err)
		case now := <-ticker.C:
			if ctx.Err() != nil {
				continue
			}
			total := moved.Load()
			mbps := float64(total-previous) * 8 / now.Sub(previousAt).Seconds() / 1e6
			previous, previousAt = total, now
			if now.Sub(started) >= warmUp {
				samples = append(samples, mbps)
			}
			report(math.Min(1, now.Sub(started).Seconds()/length.Seconds()), smooth(samples, mbps), math.Float64frombits(lastPing.Load()))
		}
	}
	cancel()
	burst := <-pings
	*used += moved.Load()
	if len(samples) == 0 || moved.Load() == 0 {
		return 0, 0, errors.Join(errRefused, failure)
	}
	return Throughput(samples), burst.Median, nil
}

func smooth(samples []float64, current float64) float64 {
	if len(samples) == 0 {
		return current
	}
	recent := samples[max(0, len(samples)-5):]
	sum := 0.0
	for _, v := range recent {
		sum += v
	}
	return sum / float64(len(recent))
}

func Throughput(samples []float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	low := int(float64(len(sorted)) * trimLow)
	high := len(sorted) - int(float64(len(sorted))*trimHigh)
	sum := 0.0
	for _, v := range sorted[low:high] {
		sum += v
	}
	return sum / float64(high-low)
}

func repeat(ctx context.Context, work func() error) error {
	failures := 0
	for ctx.Err() == nil {
		err := work()
		if ctx.Err() != nil {
			return nil
		}
		if err == nil {
			failures = 0
			continue
		}
		failures++
		if errors.Is(err, errRefused) || failures >= maxFailures {
			return err
		}
		select {
		case <-ctx.Done():
		case <-time.After(retryPause):
		}
	}
	return nil
}

type counter struct {
	io.Reader
	total *atomic.Int64
}

func (c counter) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.total.Add(int64(n))
	return n, err
}

func (r *Runner) download(end Endpoint) func(context.Context, *atomic.Int64) error {
	return func(ctx context.Context, moved *atomic.Int64) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, end.DownloadURL(downloadChunk), nil)
		if err != nil {
			return err
		}
		response, err := r.Client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("%w (HTTP %d)", errRefused, response.StatusCode)
		}
		_, err = io.CopyBuffer(io.Discard, struct{ io.Reader }{counter{response.Body, moved}}, make([]byte, 256<<10))
		return err
	}
}

func (r *Runner) upload(end Endpoint) func(context.Context, *atomic.Int64) error {
	return func(ctx context.Context, moved *atomic.Int64) error {
		body := counter{io.LimitReader(noise{}, uploadChunk), moved}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, end.UploadURL(uploadChunk), body)
		if err != nil {
			return err
		}
		request.ContentLength = uploadChunk
		request.Header.Set("Content-Type", "application/octet-stream")
		response, err := r.Client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode >= 300 {
			return fmt.Errorf("%w (HTTP %d)", errRefused, response.StatusCode)
		}
		_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return err
	}
}
