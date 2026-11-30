//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func installService() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer manager.Disconnect()

	service, err := manager.OpenService(serviceName)
	if err == nil {
		_, _ = service.Control(svc.Stop)
		time.Sleep(500 * time.Millisecond)
		config, configErr := service.Config()
		if configErr == nil {
			config.BinaryPathName = exe
			config.DisplayName = serviceDisplay
			config.StartType = mgr.StartAutomatic
			_ = service.UpdateConfig(config)
		}
		service.Close()
	} else {
		service, err = manager.CreateService(serviceName, exe, mgr.Config{
			DisplayName: serviceDisplay,
			Description: "BAIWU privileged tunnel service (profile verification and EasyTier core)",
			StartType:   mgr.StartAutomatic,
		})
		if err != nil {
			return fmt.Errorf("create service: %w", err)
		}
		service.Close()
	}
	service, err = manager.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("open service: %w", err)
	}
	defer service.Close()
	if err := service.Start(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	return nil
}

func uninstallService(keepData bool) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if err != nil {
		return nil
	}
	defer service.Close()
	_, _ = service.Control(svc.Stop)
	time.Sleep(500 * time.Millisecond)
	if err := service.Delete(); err != nil {
		return err
	}
	if shouldRemoveProgramData(keepData) {
		programData := filepath.Join(os.Getenv("ProgramData"), "BAIWU")
		if programData != "BAIWU" {
			_ = os.RemoveAll(programData)
		}
	}
	return nil
}
