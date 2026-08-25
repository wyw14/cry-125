package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/service"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	address := os.Getenv("CAVERNAIR_ADDR")
	if address == "" {
		address = "127.0.0.1:21225"
	}
	dataDir := os.Getenv("CAVERNAIR_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(".", "data")
	}
	proofWriter, err := journal.NewEvidenceStore(filepath.Join(dataDir, "journal"))
	if err != nil {
		return err
	}
	app, err := service.NewApp(dataDir, time.Now().UTC(), service.WithProofWriter(proofWriter))
	if err != nil {
		return err
	}
	server, err := api.NewServer(address, app)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.ListenAndServe(ctx)
}
