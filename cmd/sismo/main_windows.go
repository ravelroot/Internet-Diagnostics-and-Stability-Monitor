package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"sismo/internal/app"
	"sismo/internal/monitor"
	"sismo/internal/netinfo"
	"sismo/internal/platform"
	"sismo/internal/probe"
	"sismo/internal/remedy"
	"sismo/internal/shell"
	"sismo/internal/speedtest"
	"sismo/internal/store"
	"sismo/internal/traffic"
)

var version = "1.0.1"

const (
	reopenFlag    = "--reabrir"
	reopenTimeout = 15 * time.Second
	reopenPause   = 200 * time.Millisecond
	maxLogBytes   = 2 << 20
)

func main() {
	release, ok := waitForInstance()
	if !ok {
		platform.FocusWindow(shell.ClassName)
		return
	}
	defer release()
	dir, file, err := prepare()
	if err != nil {
		platform.Inform("Sismo", "O Sismo não conseguiu criar a pasta de dados.\n\n"+err.Error())
		return
	}
	defer file.Close()
	if err := run(dir); err != nil {
		slog.Error("o Sismo não abriu", "erro", err)
		text := "O Sismo não conseguiu abrir.\n\n" + err.Error()
		if errors.Is(err, shell.ErrRuntimeMissing) {
			text = "O Sismo precisa do WebView2, um componente gratuito da Microsoft que já vem no Windows 11 e na maioria dos Windows 10.\n\nBaixe o \"Evergreen Bootstrapper\" em developer.microsoft.com/microsoft-edge/webview2, instale e abra o Sismo de novo."
		}
		platform.Inform("Sismo", text)
	}
}

func waitForInstance() (func(), bool) {
	deadline := time.Now()
	if slices.Contains(os.Args[1:], reopenFlag) {
		deadline = deadline.Add(reopenTimeout)
	}
	for {
		if release, ok := platform.AcquireInstance(); ok {
			return release, true
		}
		if time.Now().After(deadline) {
			return nil, false
		}
		time.Sleep(reopenPause)
	}
}

func prepare() (string, *os.File, error) {
	dir, err := platform.DataDir()
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "sismo.log")
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		_ = os.Rename(path, path+".anterior")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", nil, err
	}
	log.SetOutput(file)
	slog.SetDefault(slog.New(slog.NewTextHandler(file, nil)))
	return dir, file, nil
}

func run(dir string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logger := slog.Default()
	elevated := platform.Elevated()
	logger.Info("iniciando", "versão", version, "administrador", elevated)

	db, err := store.Open(ctx, filepath.Join(dir, "sismo.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	pinger, err := probe.NewPinger()
	if err != nil {
		return err
	}
	commands, err := remedy.NewShell()
	if err != nil {
		return err
	}
	network := netinfo.New()
	runner := speedtest.NewRunner(pinger, version)
	sampler := &monitor.Sampler{Network: network, NewMeter: traffic.NewMeter, Interval: time.Second, Log: logger}
	engine := &monitor.Engine{Store: db, Network: network, Pinger: pinger, Speed: runner, Sampler: sampler, Second: time.Second, Awake: platform.KeepAwake, Log: logger,
		Query: func(ctx context.Context, server string, timeout time.Duration) (time.Duration, error) {
			resolver, err := probe.NewResolver(server)
			if err != nil {
				return 0, err
			}
			return resolver.Query(ctx, timeout)
		}}

	var window *shell.Window
	emit := func(name string, payload any) {
		encoded, err := app.EncodeEvent(name, payload)
		if err != nil {
			logger.Error("evento inválido", "nome", name, "erro", err)
			return
		}
		window.Send(encoded)
	}
	dark := func(theme string) bool { return theme == "dark" || theme == "system" && shell.SystemPrefersDark() }
	service, err := app.New(ctx, app.Config{Version: version, Store: db, Network: network, Pinger: pinger, Speed: runner, Engine: engine, Sampler: sampler, Shell: commands, Emit: emit, Log: logger,
		Host: app.Host{
			Elevated: elevated,
			Elevate: func() error {
				if err := platform.RelaunchElevated(); err != nil {
					return err
				}
				window.Close()
				return nil
			},
			ReportsDir: platform.ReportsDir, Open: platform.OpenFile, Reveal: platform.RevealFile,
			Theme: func(theme string) { window.Post(func() { window.Theme(dark(theme)) }) },
		}})
	if err != nil {
		return err
	}
	settings, err := db.Settings(ctx)
	if err != nil {
		return err
	}
	window, err = shell.New(shell.Options{
		DataDir:   filepath.Join(dir, "webview"),
		Dark:      dark(settings.Theme),
		OnMessage: func(message string) { service.Handle(ctx, message, func(b []byte) { window.Send(b) }) },
		ConfirmClose: func(owner uintptr) bool {
			return !engine.Running() || platform.Confirm(owner, "Sismo", "O diagnóstico está em andamento.\n\nFechar agora encerra a medição e guarda o que já foi medido. Fechar mesmo assim?")
		},
		OnFailure: func(err error) {
			logger.Error("WebView2", "erro", err)
			platform.Inform("Sismo", "A janela do Sismo parou de responder. Abra o programa de novo.\n\n"+err.Error())
		},
	})
	if err != nil {
		return err
	}
	logger.Info("janela aberta")
	window.Run()
	service.Close()
	logger.Info("encerrado")
	return nil
}
