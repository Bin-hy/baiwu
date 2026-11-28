package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/config"
	"github.com/binhy/binerp/server/internal/httpapi"
	"github.com/binhy/binerp/server/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, os.ErrClosed) {
			fmt.Fprintln(os.Stderr, "read password:", err)
			os.Exit(1)
		}
		hash, err := auth.HashPassword(strings.TrimSpace(line))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(hash)
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if cfg.AdminSeedPasswordHash != "" {
		created, err := db.SeedAdmin(context.Background(), cfg.AdminSeedUsername, cfg.AdminSeedPasswordHash)
		if err != nil {
			log.Fatal(err)
		}
		if created {
			log.Printf("seeded admin %q; change password on first login", cfg.AdminSeedUsername)
		}
	}

	mux := httpapi.New(cfg, db)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("BinERP listening on %s", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
