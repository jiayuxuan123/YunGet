package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/nasd"
)

func main() {
	var (
		addr          = flag.String("addr", envOr("YUNGETD_ADDR", ":8765"), "HTTP listen address")
		dataDir       = flag.String("data-dir", envOr("YUNGETD_DATA_DIR", "./data"), "Daemon state and 0600 master key directory")
		targetVolume  = flag.String("volume", envOr("YUNGETD_VOLUME", "./downloads"), "Target download storage volume (never falls back to root disk)")
		masterKeyFile = flag.String("master-key-file", envOr(nasd.EnvMasterKeyFile, ""), "Path to Docker secret / 0600 master key file")
		pairInitial   = flag.String("pair-device", "", "Optional device name to pair on startup and print token once")
	)
	flag.Parse()

	daemon, err := nasd.Open(nasd.Config{
		DataDir:      strings.TrimSpace(*dataDir),
		TargetVolume: strings.TrimSpace(*targetVolume),
		KeyConfig: nasd.KeyConfig{
			KeyFilePath:  strings.TrimSpace(*masterKeyFile),
			DataDir:      strings.TrimSpace(*dataDir),
			AutoGenerate: true,
		},
	})
	if err != nil {
		log.Fatalf("yungetd init failed: %v", err)
	}
	if name := strings.TrimSpace(*pairInitial); name != "" {
		dev, tok, err := daemon.PairDevice(name)
		if err != nil {
			log.Fatalf("yungetd pair device failed: %v", err)
		}
		fmt.Printf("paired device id=%s name=%q token=%s\n", dev.ID, dev.Name, tok)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           daemon.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("yungetd listening on %s (volume=%s, keySource=%s)", *addr, *targetVolume, daemon.MasterKeySource())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("yungetd server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
