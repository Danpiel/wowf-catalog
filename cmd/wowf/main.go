// Command wowf is the Forever Addons catalog's server (https://foreveraddons.danpiel.net).
//
//	wowf [--port 8080] [--host 0.0.0.0] [--config catalog.json] [--cache DIR] [--offline SNAPSHOT]
//
// The environment: WOWF_PORT, WOWF_HOST, WOWF_CACHE (the folder for the last snapshot), WOWF_REFRESH (seconds
// between reads of GitHub, 600), WOWF_COMMIT (the commit /healthz names), WOWF_READY_FILE (written once the server
// has a snapshot and listens: the launcher waits for it), WOWF_OLD_HOSTS (the site's former addresses, comma-
// separated), and for accounts and uploads WOWF_DATA and the rest internal/portal names.
//
// SIGTERM (the launcher switching to newer code, or Kubernetes stopping the pod): the server stops taking
// connections, gives the requests in progress a moment, then leaves.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	wowfcatalog "github.com/Danpiel/wowf-catalog"
	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/portal"
	"github.com/Danpiel/wowf-catalog/internal/server"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/web"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	log.SetFlags(0)
	port, _ := strconv.Atoi(env("WOWF_PORT", "8080"))
	fs := flag.NewFlagSet("wowf", flag.ExitOnError)
	fs.IntVar(&port, "port", port, "the port")
	host := fs.String("host", env("WOWF_HOST", "0.0.0.0"), "the address to listen on")
	config := fs.String("config", "", "catalog.json (default: the one built in)")
	cache := fs.String("cache", os.Getenv("WOWF_CACHE"), "folder for the last snapshot")
	offline := fs.String("offline", "", "serve this snapshot file and read nothing from GitHub")
	version := fs.Bool("version", false, "print the version and leave")
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}
	fs.Parse(args)
	if *version {
		fmt.Println(catalog.Version)
		return
	}
	if err := run(*host, port, *config, *cache, *offline); err != nil {
		log.Fatalf("wowf: %v", err)
	}
}

func run(host string, port int, configPath, cacheDir, offline string) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return fmt.Errorf("catalog.json: %w", err)
	}
	site.SetAssetVersions(web.Versions())
	readyFile := os.Getenv("WOWF_READY_FILE")
	cachePath := ""
	if cacheDir != "" {
		cachePath = filepath.Join(cacheDir, "snapshot.json")
	}
	store := server.NewStore(nil)
	srv := &server.Server{Store: store, Commit: env("WOWF_COMMIT", "local"), Static: web.Static,
		OldHosts: map[string]bool{}}
	for _, h := range strings.Split(os.Getenv("WOWF_OLD_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			srv.OldHosts[h] = true
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	pcfg := portal.ConfigFromEnv(os.Getenv, cfg.Site.URL)
	pcfg.Site = cfg.Site
	if pcfg.Data != "" {
		entries := make([]db.Entry, len(cfg.Addons))
		for i, a := range cfg.Addons {
			entries[i] = db.Entry{Name: a.Name, Kind: a.Kind}
		}
		p, err := portal.New(pcfg, store, entries)
		if err != nil {
			return fmt.Errorf("accounts and uploads: %w", err)
		}
		defer p.Close()
		srv.Portal = p
		store.Merge = p.Merge
		go p.Watch(ctx, 5*time.Second)
		state := "off"
		if pcfg.ClientID != "" && pcfg.ClientSecret != "" {
			state = "on"
		}
		log.Printf("wowf: accounts and uploads on (%s; Battle.net sign-in %s)", pcfg.Data, state)
	}
	if offline != "" {
		snap := catalog.LoadSnapshot(offline)
		if snap == nil {
			return fmt.Errorf("can't read the snapshot %s", offline)
		}
		store.Set(snap)
	} else if cachePath != "" {
		if saved := catalog.LoadSnapshot(cachePath); saved != nil && len(saved.Addons) > 0 {
			saved.Site = cfg.Site
			store.Set(saved)
		}
	}
	ln, err := server.Listen(net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	if store.Snapshot() != nil {
		server.Ready(readyFile)
	}
	if offline == "" {
		every := 600 * time.Second
		if n, err := strconv.Atoi(os.Getenv("WOWF_REFRESH")); err == nil && n > 0 {
			every = time.Duration(n) * time.Second
		}
		go server.Refresher(ctx, store, cfg, cachePath, readyFile, every)
	}
	log.Printf("wowf %s: listening on %s", catalog.Version, ln.Addr())
	err = server.Serve(ctx, ln, srv, 20*time.Second)
	time.Sleep(time.Second)
	log.Printf("wowf %s: stopped", catalog.Version)
	return err
}

func loadConfig(path string) (*catalog.Config, error) {
	if path == "" {
		return catalog.ParseConfig(wowfcatalog.CatalogJSON)
	}
	return catalog.LoadConfig(path)
}
