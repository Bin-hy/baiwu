//go:build windows

package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

type manager struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	job        windows.Handle
	core       string
	config     string
	workDir    string
	logPath    string
	readyIP    string
	readyAddr  string
	trust      *trustStore
	credential string
}

func newManager(corePath, configPath, workDir, logPath, trustPath string) (*manager, error) {
	trust, err := newTrustStore(trustPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
		return nil, err
	}
	return &manager{
		core: corePath, config: configPath, workDir: workDir, logPath: logPath, trust: trust,
	}, nil
}

func (m *manager) ready() bool {
	m.mu.Lock()
	readyIP := m.readyIP
	readyAddr := m.readyAddr
	m.mu.Unlock()

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	if readyIP != "" {
		found := false
		prefix := readyIP + "/"
		for _, addr := range addrs {
			if strings.HasPrefix(addr.String(), prefix) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if readyAddr != "" {
		conn, err := net.DialTimeout("tcp", readyAddr, 800*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
	}
	return true
}

func (m *manager) running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cmd != nil
}

func (m *manager) connect(req request) response {
	if req.Protocol != protocolVersion {
		return response{OK: false, Code: "protocol_mismatch", Error: "client and service protocol versions are incompatible"}
	}
	if m.trust == nil {
		return response{OK: false, Code: "trust_store_unavailable", Error: "profile trust store is unavailable"}
	}
	origin, err := normalizeBackendOrigin(req.BackendOrigin)
	if err != nil {
		return response{OK: false, Code: "invalid_backend_origin", Error: err.Error()}
	}
	keyBytes, canonical, err := decodeProfilePublicKey(req.ProfilePublicKey)
	if err != nil {
		return response{OK: false, Code: "invalid_profile_key", Error: err.Error()}
	}
	if entry, ok := m.trust.lookup(origin); ok {
		if entry.ProfilePublicKey != canonical {
			return response{OK: false, Code: "profile_trust_mismatch", Error: "backend profile key differs from the pinned key"}
		}
	}
	raw, err := base64.StdEncoding.DecodeString(req.Profile)
	if err != nil {
		return response{OK: false, Code: "invalid_profile", Error: "invalid profile encoding"}
	}
	sig, err := base64.StdEncoding.DecodeString(req.Signature)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(keyBytes), raw, sig) {
		return response{OK: false, Code: "invalid_profile_signature", Error: "profile signature verification failed"}
	}
	var p profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return response{OK: false, Code: "invalid_profile", Error: "invalid profile JSON"}
	}
	if err := validateProfile(&p); err != nil {
		return response{OK: false, Code: "invalid_profile", Error: err.Error()}
	}
	if _, ok := m.trust.lookup(origin); !ok {
		if err := m.trust.pin(origin, canonical); err != nil {
			return response{OK: false, Code: "trust_store_write_failed", Error: "cannot persist profile trust"}
		}
	}
	if m.running() {
		if stopped := m.stop(); stopped.Running {
			return response{OK: false, Code: "stop_failed", Error: "cannot stop previous tunnel"}
		}
	}
	if err := m.writeProfileConfig(p); err != nil {
		return response{OK: false, Code: "config_write_failed", Error: "cannot write client config: " + err.Error()}
	}
	ip, _, _ := net.ParseCIDR(p.IPv4)
	m.mu.Lock()
	m.readyIP = ip.String()
	m.readyAddr = p.ReadyAddr
	m.credential = p.CredentialSecret
	m.mu.Unlock()
	return m.startCore()
}

func (m *manager) writeProfileConfig(p profile) error {
	var b strings.Builder
	fmt.Fprintf(&b, "instance_name = \"baiwu-vpn\"\n")
	fmt.Fprintf(&b, "hostname = %q\n", safeHostname(p.DeviceID))
	fmt.Fprintf(&b, "ipv4 = %q\n", p.IPv4)
	fmt.Fprintf(&b, "listeners = [\"tcp://127.0.0.1:%d\", \"udp://127.0.0.1:%d\"]\n\n", localListener, localListener)
	b.WriteString("[network_identity]\n")
	fmt.Fprintf(&b, "network_name = %q\n\n", p.NetworkName)
	for _, peer := range p.PeerURLs {
		b.WriteString("[[peer]]\n")
		fmt.Fprintf(&b, "uri = %q\n\n", peer)
	}
	b.WriteString("[flags]\n")
	b.WriteString("enable_encryption = true\n")
	fmt.Fprintf(&b, "mtu = %d\n", p.MTU)
	b.WriteString("accept_dns = false\n")
	tmp := m.config + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, m.config)
}

func (m *manager) startCore() response {
	m.mu.Lock()
	if m.cmd != nil {
		pid := m.cmd.Process.Pid
		m.mu.Unlock()
		return response{OK: true, Running: true, Ready: m.ready(), PID: pid, Error: "tunnel is already running"}
	}
	credential := m.credential
	logFile, err := os.OpenFile(m.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		m.mu.Unlock()
		return response{OK: false, Code: "log_open_failed", Error: err.Error()}
	}
	cmd := exec.Command(m.core, "-c", m.config, "-r", localRPCPortal, "--console-log-level", "warn", "--file-log-level", "warn")
	cmd.Dir = m.workDir
	env := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "ET_CREDENTIAL=") {
			env = append(env, entry)
		}
	}
	if credential != "" {
		env = append(env, "ET_CREDENTIAL="+credential)
	}
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		m.mu.Unlock()
		return response{OK: false, Code: "core_start_failed", Error: err.Error()}
	}
	job, _ := createJobObject()
	if job != 0 {
		_ = assignProcessToJob(job, cmd.Process.Pid)
	}
	m.cmd = cmd
	m.job = job
	pid := cmd.Process.Pid
	m.mu.Unlock()

	go func(c *exec.Cmd, f *os.File) {
		err := c.Wait()
		_ = f.Close()
		m.mu.Lock()
		if m.cmd == c {
			m.cmd = nil
		}
		if m.job != 0 {
			_ = windows.CloseHandle(m.job)
			m.job = 0
		}
		m.mu.Unlock()
		log.Printf("core exited: %v", err)
	}(cmd, logFile)

	deadline := time.Now().Add(connectWaitLimit * time.Second)
	for time.Now().Before(deadline) {
		if m.ready() {
			return response{OK: true, Running: true, Ready: true, PID: pid}
		}
		time.Sleep(300 * time.Millisecond)
	}
	running := m.running()
	return response{OK: running, Running: running, Ready: false, PID: pid, Error: "tunnel started; waiting for network readiness"}
}

func (m *manager) stop() response {
	m.mu.Lock()
	cmd := m.cmd
	job := m.job
	m.mu.Unlock()
	if cmd == nil {
		return response{OK: true, Running: false, Ready: false}
	}
	pid := cmd.Process.Pid
	if job != 0 {
		_ = windows.TerminateJobObject(job, 1)
	}
	_ = cmd.Process.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !m.running() {
			return response{OK: true, Running: false, Ready: false, PID: pid}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return response{OK: false, Running: m.running(), Ready: m.ready(), PID: pid, Code: "stop_timeout", Error: "core did not stop in time"}
}

func (m *manager) status() response {
	m.mu.Lock()
	cmd := m.cmd
	m.mu.Unlock()
	pid := 0
	if cmd != nil {
		pid = cmd.Process.Pid
	}
	running := cmd != nil
	return response{OK: true, Running: running, Ready: running && m.ready(), PID: pid}
}

func (m *manager) resetTrust(req request) response {
	if req.Protocol != protocolVersion {
		return response{OK: false, Code: "protocol_mismatch", Error: "client and service protocol versions are incompatible"}
	}
	if m.trust == nil {
		return response{OK: false, Code: "trust_store_unavailable", Error: "profile trust store is unavailable"}
	}
	origin, err := normalizeBackendOrigin(req.BackendOrigin)
	if err != nil {
		return response{OK: false, Code: "invalid_backend_origin", Error: err.Error()}
	}
	if _, err := m.trust.reset(origin); err != nil {
		return response{OK: false, Code: "trust_store_write_failed", Error: "cannot update profile trust"}
	}
	return response{OK: true}
}

func (m *manager) dispatch(req request) response {
	switch strings.ToLower(strings.TrimSpace(req.Cmd)) {
	case "connect":
		return m.connect(req)
	case "stop", "disconnect":
		return m.stop()
	case "reset-trust":
		return m.resetTrust(req)
	case "status", "":
		return m.status()
	default:
		return response{OK: false, Code: "unknown_command", Error: "unknown command"}
	}
}
