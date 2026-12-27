package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/app"
	"sismo/internal/model"
	"sismo/internal/monitor"
	"sismo/internal/simulate"
	"sismo/internal/store"
	"sismo/ui"
)

const shim = `window.chrome??={};window.chrome.webview={postMessage:(m)=>fetch("/rpc",{method:"POST",body:m}).then((r)=>r.json()).then((r)=>window.sismoReceive(r))};new EventSource("/events").onmessage=(e)=>window.sismoReceive(JSON.parse(e.data));`

type hub struct {
	mutex   sync.Mutex
	clients map[chan []byte]bool
}

func (h *hub) emit(name string, payload any) {
	encoded, err := app.EncodeEvent(name, payload)
	if err != nil {
		log.Print(err)
		return
	}
	h.mutex.Lock()
	defer h.mutex.Unlock()
	for c := range h.clients {
		select {
		case c <- encoded:
		default:
		}
	}
}

func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	client := make(chan []byte, 256)
	h.mutex.Lock()
	h.clients[client] = true
	h.mutex.Unlock()
	defer func() {
		h.mutex.Lock()
		delete(h.clients, client)
		h.mutex.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	control := http.NewResponseController(w)
	_ = control.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case message := <-client:
			fmt.Fprintf(w, "data: %s\n\n", message)
			_ = control.Flush()
		}
	}
}

func main() {
	address := flag.String("endereco", "127.0.0.1:8421", "endereço local da prévia")
	second := flag.Duration("segundo", 20*time.Millisecond, "duração de um segundo simulado")
	limited := flag.Bool("limitado", false, "simula o uso sem permissão de administrador")
	seed := flag.Bool("exemplos", true, "preenche o histórico com diagnósticos de exemplo")
	flag.Parse()
	if err := run(*address, *second, *limited, *seed); err != nil {
		log.Fatal(err)
	}
}

func run(address string, second time.Duration, limited, seed bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	dir, err := os.MkdirTemp("", "sismo-previa-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	db, err := store.Open(ctx, filepath.Join(dir, "sismo.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	if seed {
		if err := fill(ctx, db); err != nil {
			return err
		}
	}
	world := &simulate.World{Scene: simulate.Demo(), Second: second}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	sampler := &monitor.Sampler{Network: world, NewMeter: world.NewMeter, Interval: second, Log: logger}
	engine := &monitor.Engine{Store: db, Network: world, Pinger: world, Speed: world, Sampler: sampler, Query: world.Query, Second: second, Log: logger,
		Awake: func(on bool) {
			if on {
				world.Restart()
			}
		}}
	events := &hub{clients: map[chan []byte]bool{}}
	show := func(path string) error {
		logger.Info("abrir", "arquivo", path)
		return nil
	}
	a, err := app.New(ctx, app.Config{Version: "1.0.0", Store: db, Network: world, Pinger: world, Speed: world, Engine: engine, Sampler: sampler, Shell: simulate.Shell{}, Emit: events.emit, Log: logger,
		Host: app.Host{Elevated: !limited, Elevate: func() error { return nil }, ReportsDir: func() (string, error) { return dir, nil }, Open: show, Reveal: show}})
	if err != nil {
		return err
	}
	defer a.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /previa.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, shim)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		content, kind, found := ui.Load(r.URL.Path)
		if !found {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/" {
			content = bytes.Replace(content, []byte("<head>"), []byte(`<head><script src="previa.js"></script>`), 1)
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Content-Security-Policy", ui.Policy+"; connect-src 'self'")
		_, _ = w.Write(content)
	})
	mux.HandleFunc("GET /events", events.stream)
	mux.HandleFunc("POST /rpc", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		answer := make(chan []byte, 1)
		a.Handle(ctx, string(body), func(b []byte) { answer <- b })
		select {
		case b := <-answer:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(b)
		case <-r.Context().Done():
		}
	})
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	log.Printf("prévia em http://%s", listener.Addr())
	if err := server.Serve(listener); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

func fill(ctx context.Context, db *store.Store) error {
	samples := []struct {
		days    int
		seconds int
		scene   simulate.Scene
	}{{9, 3600, simulate.Calm()}, {4, 1800, simulate.Demo()}, {1, 3600, simulate.Demo()}}
	for _, x := range samples {
		started := time.Now().AddDate(0, 0, -x.days).Truncate(time.Hour)
		session, targets, err := db.CreateSession(ctx, model.Session{StartedAt: started, PlannedSeconds: x.seconds, Status: model.SessionRunning, Adapter: simulate.Adapter(), ISP: "Operadora Exemplo", PerApp: true}, simulate.Targets())
		if err != nil {
			return err
		}
		session.ElapsedSeconds = x.seconds
		in := x.scene.Input(session)
		batch := store.Batch{Links: in.Link, DNS: in.DNS, Elapsed: x.seconds}
		for i := range in.Targets {
			for _, p := range in.Targets[i].Samples {
				p.TargetID = targets[i].ID
				batch.Pings = append(batch.Pings, p)
			}
		}
		for _, a := range in.Apps {
			saved, err := db.EnsureApp(ctx, a.App)
			if err != nil {
				return err
			}
			for _, t := range a.Samples {
				t.AppID = saved.ID
				batch.Traffic = append(batch.Traffic, t)
			}
		}
		if err := db.Append(ctx, session.ID, batch); err != nil {
			return err
		}
		for i := range 4 {
			factor := 1 - 0.07*float64(i%3)
			if _, err := db.SaveSpeedTest(ctx, model.SpeedTest{SessionID: session.ID, Second: i * x.seconds / 4, StartedAt: started.Add(time.Duration(i*x.seconds/4) * time.Second), Provider: "cloudflare", Server: "Cloudflare",
				Location: "Rio de Janeiro", ISP: "Operadora Exemplo", Connection: model.AdapterWiFi, Mode: "multi", PingMS: 11, JitterMS: 1.8, DownMbps: x.scene.DownMbps * factor, UpMbps: x.scene.UpMbps * factor, LoadedDownMS: 48, LoadedUpMS: 96, BytesUsed: 540_000_000}); err != nil {
				return err
			}
		}
		loaded, err := db.Load(ctx, session.ID)
		if err != nil {
			return err
		}
		if err := db.FinishSession(ctx, analysis.Analyze(loaded), model.SessionCompleted, started.Add(time.Duration(x.seconds)*time.Second)); err != nil {
			return err
		}
	}
	return nil
}
