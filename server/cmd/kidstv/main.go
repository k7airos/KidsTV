package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/k7airos/kidstv/server/internal/api"
	"github.com/k7airos/kidstv/server/internal/config"
	"github.com/k7airos/kidstv/server/internal/mcp"
	"github.com/k7airos/kidstv/server/internal/progress"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := runMCP(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "kidstv-server mcp error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	cfg := config.Load(os.Args[1:])
	store, err := progress.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open progress store: %v", err)
	}
	srv, err := api.NewServer(cfg, store)
	if err != nil {
		log.Fatalf("init server: %v", err)
	}
	defer srv.Close()

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		srv.LogStartup()
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen %s: %v", cfg.Addr, err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func runMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	defaultEndpoint := os.Getenv("KIDSTV_ENDPOINT")
	if defaultEndpoint == "" {
		defaultEndpoint = "http://127.0.0.1:8097"
	}
	defaultToken := os.Getenv("KIDSTV_AGENT_TOKEN")
	defaultRoom := os.Getenv("KIDSTV_DEFAULT_ROOM")
	if defaultRoom == "" {
		defaultRoom = "1001"
	}

	endpoint := fs.String("endpoint", defaultEndpoint, "KidsTV Companion Engine base URL (env KIDSTV_ENDPOINT)")
	token := fs.String("token", defaultToken, "Bearer token for /api/v1/agent/* (env KIDSTV_AGENT_TOKEN)")
	roomCode := fs.String("room", defaultRoom, "Default room code when omitted in tool arguments")
	if err := fs.Parse(args); err != nil {
		return err
	}

	srv, err := mcp.NewServer(mcp.Options{
		Endpoint:    *endpoint,
		Token:       *token,
		DefaultRoom: *roomCode,
	}, os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		return err
	}
	return srv.Serve()
}
