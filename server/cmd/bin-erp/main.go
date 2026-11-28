package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/config"
	"github.com/binhy/binerp/server/internal/easytier"
	"github.com/binhy/binerp/server/internal/httpapi"
	"github.com/binhy/binerp/server/internal/profile"
	"github.com/binhy/binerp/server/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrClosed) {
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

	if len(os.Args) > 1 && os.Args[1] == "gen-profile-key" {
		path := "data/profile.key"
		if len(os.Args) > 2 {
			path = os.Args[2]
		}
		publicKey, err := profile.Generate(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(publicKey)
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

	purge := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cutoff := time.Now().AddDate(0, 0, -cfg.AuditRetentionDays).Unix()
		if err := db.PurgeAuditsBefore(ctx, cutoff); err != nil {
			log.Printf("purge audits: %v", err)
		}
		if err := db.PurgeExpiredSessions(ctx); err != nil {
			log.Printf("purge sessions: %v", err)
		}
		if err := db.PurgeExpiredNonces(ctx); err != nil {
			log.Printf("purge nonces: %v", err)
		}
	}
	purge()
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			purge()
		}
	}()

	signer, err := profile.Load(cfg.ProfileKeyPath)
	if err != nil {
		log.Fatalf("load profile signer (run bin-erp gen-profile-key first): %v", err)
	}
	oidcService, err := auth.NewOIDC(context.Background(), cfg.OIDCIssuer, cfg.OIDCClientID, cfg.OIDCClientSecret, cfg.OIDCMacRedirect, cfg.OIDCScopes)
	if err != nil {
		log.Fatal(err)
	}

	var easytierAdmin easytier.Admin
	if cfg.EasyTierCentralURL != "" {
		central, err := easytier.NewCentralHTTP(cfg.EasyTierCentralURL, cfg.EasyTierCentralUser, cfg.EasyTierCentralPass)
		if err != nil {
			log.Fatalf("configure EasyTier central adapter: %v", err)
		}
		easytierAdmin = central
		log.Printf("EasyTier admin adapter: central (%s)", cfg.EasyTierCentralURL)
	} else {
		easytierAdmin = easytier.NewSSH()
		log.Printf("EasyTier admin adapter: SSH")
	}

	adminCount, err := db.CountAdmins(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	if cfg.AdminSeedPasswordHash != "" {
		if err := auth.ValidatePasswordHash(cfg.AdminSeedPasswordHash); err != nil {
			log.Fatalf("ADMIN_SEED_PASSWORD_HASH is invalid: %v", err)
		}
	}
	if adminCount == 0 && cfg.AdminSeedPasswordHash == "" {
		log.Fatal("ADMIN_SEED_PASSWORD_HASH is required for an empty database")
	}
	if cfg.AdminSeedPasswordHash != "" {
		created, err := db.SeedAdmin(context.Background(), cfg.AdminSeedUsername, cfg.AdminSeedPasswordHash)
		if err != nil {
			log.Fatal(err)
		}
		if created {
			log.Printf("seeded admin %q; change password on first login", cfg.AdminSeedUsername)
		}
	}

	handler := httpapi.NewWithDeps(cfg, db, httpapi.Deps{
		OIDC:          oidcService,
		Signer:        signer,
		EasytierAdmin: easytierAdmin,
	})
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler.Handler(),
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
