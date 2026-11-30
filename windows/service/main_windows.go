//go:build windows

package main

import (
	"log"
	"os"
	"os/signal"
	"path/filepath"

	"golang.org/x/sys/windows/svc"
)

type serviceHandler struct {
	manager *manager
	pipe    *pipeServer
}

func (h *serviceHandler) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	pipe, err := listenPipe(h.manager)
	if err != nil {
		log.Printf("start pipe: %v", err)
		changes <- svc.Status{State: svc.Stopped}
		return true, 1
	}
	h.pipe = pipe
	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for change := range requests {
		switch change.Cmd {
		case svc.Interrogate:
			changes <- change.CurrentStatus
		case svc.Stop, svc.Shutdown:
			changes <- svc.Status{State: svc.StopPending}
			pipe.Close()
			_ = h.manager.stop()
			changes <- svc.Status{State: svc.Stopped}
			return false, 0
		}
	}
	return false, 0
}

func runConsole(m *manager) {
	pipe, err := listenPipe(m)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("BAIWU service console mode, pipe=%s", pipeName)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	pipe.Close()
	_ = m.stop()
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--install":
			if err := installService(); err != nil {
				_ = os.WriteFile(`C:\baiwu-service-install.log`, []byte(err.Error()), 0600)
				log.Fatal(err)
			}
			return
		case "--uninstall":
			if err := uninstallService(uninstallKeepsData(os.Args[1:])); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	serviceDir := filepath.Dir(exe)
	programData := filepath.Join(os.Getenv("ProgramData"), "BAIWU")
	if programData == "BAIWU" {
		programData = filepath.Join(serviceDir, "data")
	}
	helperLog := filepath.Join(programData, "logs", "service.log")
	_ = os.MkdirAll(filepath.Dir(helperLog), 0755)
	if f, err := os.OpenFile(helperLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); err == nil {
		log.SetOutput(f)
		defer f.Close()
	}
	m, err := newManager(
		filepath.Join(serviceDir, "easytier-core.exe"),
		filepath.Join(programData, "client.toml"),
		programData,
		filepath.Join(programData, "logs", "core.log"),
		filepath.Join(programData, "trust.json"),
	)
	if err != nil {
		log.Fatal(err)
	}
	isService, err := svc.IsWindowsService()
	if err != nil {
		log.Fatal(err)
	}
	if !isService {
		runConsole(m)
		return
	}
	if err := svc.Run(serviceName, &serviceHandler{manager: m}); err != nil {
		log.Fatal(err)
	}
}
