//go:build linux

package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

type helperConfig struct {
	socket    string
	core      string
	config    string
	trust     string
	coreLog   string
	helperLog string
}

func runHelper(cfg helperConfig, stop <-chan os.Signal) error {
	if cfg.helperLog != "" {
		if f, err := openLogFile(cfg.helperLog); err == nil {
			log.SetOutput(f)
			defer f.Close()
		} else {
			log.Printf("open helper log: %v", err)
		}
	}
	m, err := newManager(cfg.core, cfg.config, filepath.Dir(cfg.config), cfg.coreLog, cfg.trust)
	if err != nil {
		return err
	}
	server, err := listenSocket(m, cfg.socket)
	if err != nil {
		return err
	}
	log.Printf("baiwu-helper %s listening on %s", serviceVersion, cfg.socket)
	if stop != nil {
		<-stop
	}
	server.Close()
	_ = m.stop()
	log.Printf("baiwu-helper stopped")
	return nil
}

func main() {
	var cfg helperConfig
	flag.StringVar(&cfg.socket, "socket", socketPath, "unix socket path")
	flag.StringVar(&cfg.core, "core", "/usr/lib/baiwu/easytier-core", "easytier-core path")
	flag.StringVar(&cfg.config, "config", "/var/lib/baiwu/client.toml", "client config path")
	flag.StringVar(&cfg.trust, "trust", "/var/lib/baiwu/trust.json", "profile trust store path")
	flag.StringVar(&cfg.coreLog, "log", "/var/log/baiwu/core.log", "core log path")
	flag.StringVar(&cfg.helperLog, "helper-log", "/var/log/baiwu/helper.log", "helper log path")
	flag.Parse()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	if err := runHelper(cfg, stop); err != nil {
		log.Fatal(err)
	}
}
