package server

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
)

// Listen opens the port with SO_REUSEPORT where the system has it, so a newer copy can start beside the running
// one before that one stops (the launcher's switch).
func Listen(addr string) (net.Listener, error) {
	lc := net.ListenConfig{Control: reusePort}
	return lc.Listen(context.Background(), "tcp", addr)
}

// Refresher reads the catalog from GitHub now and every interval, keeping the last good snapshot on disk
// (cachePath, "" for none) and writing readyFile once there is one.
func Refresher(ctx context.Context, store *Store, cfg *catalog.Config, cachePath, readyFile string, every time.Duration) {
	fetch := catalog.NewFetcher()
	for {
		started := time.Now()
		snap := catalog.Build(cfg, fetch, store.Base(), func(f string, a ...any) { log.Printf(f, a...) })
		if len(snap.Addons) > 0 {
			store.Set(snap)
			if cachePath != "" {
				if err := catalog.SaveJSON(cachePath, snap); err != nil {
					log.Printf("wowf: saving the snapshot failed: %v", err)
				}
			}
			Ready(readyFile)
			log.Printf("wowf: catalog read: %d addons in %.1fs", len(snap.Addons), time.Since(started).Seconds())
		} else {
			log.Printf("wowf: refresh read no addons; keeping the last snapshot")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// Ready writes the file the launcher waits for (once; "" for none).
func Ready(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	if f, err := os.Create(path); err == nil {
		f.Close()
	}
}

// Serve answers on ln until ctx ends, then stops taking connections and gives the requests in progress up to
// grace to finish.
func Serve(ctx context.Context, ln net.Listener, h http.Handler, grace time.Duration) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 20 * time.Second, IdleTimeout: 120 * time.Second,
		MaxHeaderBytes: 64 << 10, ErrorLog: log.New(os.Stderr, "http: ", 0)}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := srv.Shutdown(sctx)
	if errors.Is(err, context.DeadlineExceeded) {
		srv.Close()
	}
	return nil
}
