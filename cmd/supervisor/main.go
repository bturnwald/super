package main

import (
	"bas-supervisor/internal/api"
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/diag"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/safeguard"
	"bas-supervisor/internal/store"
	"bas-supervisor/internal/sysrestart"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kardianos/service"
)

var logger service.Logger

// program implements service.Interface.
type program struct {
	dataDir     string
	addr        string
	projectFile string

	cancel context.CancelFunc
	done   chan struct{}
}

func (p *program) Start(s service.Service) error {
	p.done = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go func() {
		defer close(p.done)
		safeguard.Try("main.run", func() {
			if err := run(ctx, p.dataDir, p.addr, p.projectFile); err != nil {
				log.Printf("supervisor error: %v", err)
			}
		})
	}()
	return nil
}

func (p *program) Stop(_ service.Service) error {
	if p.cancel != nil {
		p.cancel()
	}
	select {
	case <-p.done:
	case <-time.After(15 * time.Second):
		log.Println("supervisor: graceful stop timed out")
	}
	return nil
}

func main() {
	dataDir := flag.String("data", defaultDataDir(), "data directory for databases and config")
	addr := flag.String("addr", ":8080", "API server listen address")
	projectFile := flag.String("project", "", "path to project JSON file (for initial seeding)")
	svcAction := flag.String("service", "", "service control action: install, uninstall, start, stop, restart")
	flag.Parse()

	prg := &program{
		dataDir:     *dataDir,
		addr:        *addr,
		projectFile: *projectFile,
	}

	svcConfig := &service.Config{
		Name:        sysrestart.ServiceName,
		DisplayName: "BAS Supervisor",
		Description: "Building Automation System supervisor runtime",
		Arguments:   []string{"-data", *dataDir, "-addr", *addr},
		// Auto-restart on crash is on by default at install time. The actual
		// enabled/disabled state is reconciled against the user's stored
		// preference every time the service starts — see run() below — so a
		// toggle flipped in the Settings page takes effect without a reinstall.
		Option: service.KeyValue{
			"OnFailure":              "restart",
			"OnFailureDelayDuration": sysrestart.RestartDelay.String(),
			"OnFailureResetPeriod":   sysrestart.ResetPeriod,
		},
	}

	svc, err := service.New(prg, svcConfig)
	if err != nil {
		log.Fatal(err)
	}
	logger, _ = svc.Logger(nil)

	if *svcAction != "" {
		if err := service.Control(svc, *svcAction); err != nil {
			log.Fatalf("service control %q: %v", *svcAction, err)
		}
		log.Printf("service action %q completed", *svcAction)
		return
	}

	// When running interactively (not as a service), wire Ctrl-C ourselves
	// and call the program methods directly so the run logic is shared.
	if !service.Interactive() {
		if err := svc.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	// Interactive mode.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *dataDir, *addr, *projectFile); err != nil {
		log.Fatal(err)
	}
}

// run is the core supervisor logic, shared between service and interactive modes.
func run(ctx context.Context, dataDir, addr, projectFile string) error {
	diagBuf := diag.NewRingBuffer(2000)
	log.SetOutput(io.MultiWriter(os.Stderr, diagBuf))

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}

	st, err := store.Open(dataDir)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()
	log.Printf("store opened: %s", dataDir)

	// Reconcile OS-level crash recovery with the user's stored preference
	// (Settings page toggle) every startup — this is a no-op error when
	// running interactively / not installed as a Windows service.
	if !service.Interactive() {
		if err := sysrestart.SetRecoveryEnabled(sysrestart.ServiceName, sysrestart.Enabled(st)); err != nil {
			log.Printf("sysrestart: %v", err)
		}
	}

	b := bus.New()
	eng := engine.New(b)
	eng.SetStore(st)

	if err := loadFromStore(eng, st, projectFile); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Create server first so SetSlotPusher is registered before engine starts
	// sheet executors — otherwise onWave is never wired up.
	srv := api.NewServer(eng, b, st, diagBuf, addr)

	// History recorder: subscribe to all point updates.
	go recordHistory(ctx, b, st)

	if err := eng.Start(ctx); err != nil {
		return fmt.Errorf("engine start: %w", err)
	}
	log.Println("engine running")

	restoreVirtualValues(eng, st)
	log.Printf("API listening on %s", addr)

	if err := srv.Start(ctx); err != nil {
		return fmt.Errorf("api server: %w", err)
	}

	eng.Stop()
	log.Println("supervisor stopped")
	return nil
}

// loadFromStore loads config from the store. If the store is empty and a project
// file is specified, it seeds from the JSON file and saves the config.
func loadFromStore(eng *engine.Engine, st *store.Store, projectFile string) error {
	networks, err := st.LoadNetworks()
	if err != nil {
		return fmt.Errorf("load networks: %w", err)
	}
	devices, err := st.LoadDevices()
	if err != nil {
		return fmt.Errorf("load devices: %w", err)
	}
	points, err := st.LoadPoints()
	if err != nil {
		return fmt.Errorf("load points: %w", err)
	}
	sheets, err := st.LoadSheets()
	if err != nil {
		return fmt.Errorf("load sheets: %w", err)
	}

	// First boot: seed from project file if the store is empty.
	if len(networks) == 0 && projectFile != "" {
		log.Printf("store empty — seeding from %s", projectFile)
		return seedFromProjectFile(eng, st, projectFile)
	}

	// Project name defaults to "" (triggers setup wizard on first run).
	p := &engine.Project{}
	if name, ok := st.GetMeta("project_name"); ok {
		p.Name = name
	}
	for _, n := range networks {
		p.Networks = append(p.Networks, n)
	}
	for _, d := range devices {
		p.Devices = append(p.Devices, d)
	}
	for _, pt := range points {
		p.Points = append(p.Points, pt)
	}
	eng.Load(p)

	for _, row := range sheets {
		s, err := dataflow.LoadSheetFromJSON([]byte(row.Payload))
		if err != nil {
			log.Printf("skip sheet %s: %v", row.ID, err)
			continue
		}
		if err := eng.AddSheet(s); err != nil {
			log.Printf("skip sheet %s: %v", row.ID, err)
			continue
		}
	}

	log.Printf("loaded: %d network(s), %d device(s), %d point(s), %d sheet(s)",
		len(networks), len(devices), len(points), len(sheets))
	return nil
}

func seedFromProjectFile(eng *engine.Engine, st *store.Store, path string) error {
	project, err := engine.LoadProject(path)
	if err != nil {
		return err
	}
	eng.Load(project)

	if project.Name != "" {
		_ = st.SetMeta("project_name", project.Name)
	}

	for _, n := range project.Networks {
		if err := st.SaveNetwork(n); err != nil {
			return fmt.Errorf("seed network %s: %w", n.Path, err)
		}
	}
	for _, d := range project.Devices {
		if err := st.SaveDevice(d); err != nil {
			return fmt.Errorf("seed device %s: %w", d.Path, err)
		}
	}
	for _, pt := range project.Points {
		if err := st.SavePoint(pt); err != nil {
			return fmt.Errorf("seed point %s: %w", pt.Path, err)
		}
	}

	for _, sp := range project.SheetPaths {
		s, err := dataflow.LoadSheetFromFile(sp)
		if err != nil {
			log.Printf("skip sheet file %s: %v", sp, err)
			continue
		}
		if err := eng.AddSheet(s); err != nil {
			log.Printf("skip sheet %s: %v", sp, err)
			continue
		}
		if payload, err := json.Marshal(s); err == nil {
			_ = st.SaveSheet(s.ID, s.Name, s.FolderID, string(payload))
		}
	}

	log.Printf("seeded: %d network(s), %d device(s), %d point(s)",
		len(project.Networks), len(project.Devices), len(project.Points))
	return nil
}

// restoreVirtualValues replays persisted point values into virtual drivers after startup.
// Non-virtual points are skipped — they get their values from the next device poll.
func restoreVirtualValues(eng *engine.Engine, st *store.Store) {
	if st == nil {
		return
	}
	values, err := st.LoadPointValues()
	if err != nil {
		log.Printf("restore virtual values: %v", err)
		return
	}
	reg := eng.Registry()
	restored := 0
	for path, raw := range values {
		pt, ok := reg.Point(path)
		if !ok {
			continue
		}
		net, err := reg.NetworkForDevice(pt.DevicePath)
		if err != nil || net.Protocol != "virtual" {
			continue
		}
		if err := eng.WritePoint(context.Background(), path, model.NewValue(raw)); err != nil {
			log.Printf("restore %s: %v", path, err)
			continue
		}
		restored++
	}
	if restored > 0 {
		log.Printf("restored %d virtual point value(s)", restored)
	}
}

// recordHistory subscribes to all bus events and persists them to the history store.
func recordHistory(ctx context.Context, b *bus.Bus, st *store.Store) {
	ch, unsub := b.SubscribeAll()
	defer unsub()
	for {
		select {
		case ev := <-ch:
			safeguard.Try("main.recordHistory.event", func() {
				st.RecordValue(ev.Path, model.Value{
					Raw:       ev.Value.Raw,
					Timestamp: ev.Value.Timestamp,
					Status:    ev.Value.Status,
				})
			})
		case <-ctx.Done():
			return
		}
	}
}

func defaultDataDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "bas-supervisor")
	}
	return "data"
}
