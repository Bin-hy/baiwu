package main

import (
	"bufio"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const protocolVersion = 2
const helperVersion = "0.1.0"
const localListenerPort = 13020
const localRPCPortal = "127.0.0.1:15889"

type request struct {
	Protocol         int    `json:"protocol"`
	Cmd              string `json:"cmd"`
	BackendOrigin    string `json:"backend_origin,omitempty"`
	ProfilePublicKey string `json:"profile_public_key,omitempty"`
	Profile          string `json:"profile,omitempty"`
	Signature        string `json:"signature,omitempty"`
}

type profile struct {
	Version          int      `json:"version"`
	DeviceID         string   `json:"device_id"`
	NetworkName      string   `json:"network_name"`
	CredentialSecret string   `json:"credential_secret"`
	PeerURLs         []string `json:"peer_urls"`
	IPv4             string   `json:"ipv4"`
	MTU              int      `json:"mtu"`
	ReadyAddr        string   `json:"ready_addr"`
	ExpiresAt        int64    `json:"expires_at"`
}

type response struct {
	OK       bool   `json:"ok"`
	Running  bool   `json:"running"`
	Ready    bool   `json:"ready"`
	PID      int    `json:"pid,omitempty"`
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	Code     string `json:"code,omitempty"`
	Error    string `json:"error,omitempty"`
}

type manager struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	core       string
	config     string
	workDir    string
	logPath    string
	readyIP    string
	readyAddr  string
	pubKey     ed25519.PublicKey
	trust      *trustStore
	credential string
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
		conn.Close()
	}
	return true
}

func (m *manager) running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cmd != nil
}

func (m *manager) startCore(configPath string) response {
	m.mu.Lock()
	if m.cmd != nil {
		pid := m.cmd.Process.Pid
		m.mu.Unlock()
		return response{OK: true, Running: true, Ready: m.ready(), PID: pid, Error: "隧道已在运行"}
	}
	credential := m.credential

	logFile, err := os.OpenFile(m.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		m.mu.Unlock()
		return response{OK: false, Error: err.Error()}
	}

	cmd := exec.Command(m.core,
		"-c", configPath,
		"-r", localRPCPortal,
		"--console-log-level", "warn",
		"--file-log-level", "warn",
	)
	cmd.Dir = m.workDir
	env := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "ET_CREDENTIAL=") {
			env = append(env, entry)
		}
	}
	env = append(env, "HOME=/var/root")
	if credential != "" {
		env = append(env, "ET_CREDENTIAL="+credential)
	}
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		logFile.Close()
		m.mu.Unlock()
		return response{OK: false, Error: err.Error()}
	}
	m.cmd = cmd
	pid := cmd.Process.Pid
	m.mu.Unlock()

	go func(c *exec.Cmd, f *os.File) {
		err := c.Wait()
		f.Close()
		m.mu.Lock()
		if m.cmd == c {
			m.cmd = nil
		}
		m.mu.Unlock()
		log.Printf("core exited: %v", err)
	}(cmd, logFile)

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if m.ready() {
			return response{OK: true, Running: true, Ready: true, PID: pid}
		}
		time.Sleep(300 * time.Millisecond)
	}
	running := m.running()
	return response{OK: running, Running: running, Ready: false, PID: pid, Error: "隧道已启动，正在同步路由"}
}

var networkNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
var deviceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

func validateProfile(p *profile) error {
	if p.Version != 1 {
		return fmt.Errorf("不支持的 profile 版本")
	}
	if !networkNamePattern.MatchString(p.NetworkName) {
		return fmt.Errorf("network_name 无效")
	}
	if p.CredentialSecret == "" {
		return fmt.Errorf("缺少设备凭据")
	}
	credential, err := base64.StdEncoding.DecodeString(p.CredentialSecret)
	if err != nil || len(credential) != 32 {
		return fmt.Errorf("设备凭据格式无效")
	}
	if !deviceIDPattern.MatchString(p.DeviceID) {
		return fmt.Errorf("device_id 无效")
	}
	if len(p.PeerURLs) == 0 || len(p.PeerURLs) > 8 {
		return fmt.Errorf("peer_urls 无效")
	}
	for _, raw := range p.PeerURLs {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || u.Port() == "" {
			return fmt.Errorf("peer url 无效")
		}
		switch u.Scheme {
		case "tcp", "udp", "ws", "wss", "quic", "wg":
		default:
			return fmt.Errorf("不支持的 peer 协议")
		}
	}
	ip, _, err := net.ParseCIDR(p.IPv4)
	if err != nil || ip.To4() == nil {
		return fmt.Errorf("ipv4 无效")
	}
	if p.MTU == 0 {
		p.MTU = 1360
	}
	if p.MTU < 576 || p.MTU > 1500 {
		return fmt.Errorf("mtu 无效")
	}
	if p.ExpiresAt <= time.Now().Unix() {
		return fmt.Errorf("profile 已过期")
	}
	if p.ReadyAddr != "" {
		if _, _, err := net.SplitHostPort(p.ReadyAddr); err != nil {
			return fmt.Errorf("ready_addr 无效")
		}
	}
	return nil
}

func safeHostname(deviceID string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(deviceID) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	host := strings.Trim(b.String(), "-")
	if host == "" {
		host = "device"
	}
	if len(host) > 50 {
		host = host[:50]
	}
	return "binerp-" + host
}

func (m *manager) writeProfileConfig(p profile) error {
	var b strings.Builder
	fmt.Fprintf(&b, "instance_name = \"binerp-vpn\"\n")
	fmt.Fprintf(&b, "hostname = %q\n", safeHostname(p.DeviceID))
	fmt.Fprintf(&b, "ipv4 = %q\n", p.IPv4)
	fmt.Fprintf(&b, "listeners = [\"tcp://127.0.0.1:%d\", \"udp://127.0.0.1:%d\"]\n\n", localListenerPort, localListenerPort)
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
	if err := os.Chmod(tmp, 0600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, m.config)
}

func (m *manager) connect(req request) response {
	if req.Protocol != 1 && req.Protocol != protocolVersion {
		return response{OK: false, Code: "protocol_mismatch", Error: "客户端与 Helper 协议版本不兼容"}
	}
	var verifyKey ed25519.PublicKey
	var pinOrigin, pinKey string
	if req.Protocol == protocolVersion {
		if m.trust == nil {
			return response{OK: false, Code: "trust_store_unavailable", Error: "profile 信任库不可用"}
		}
		origin, err := normalizeBackendOrigin(req.BackendOrigin)
		if err != nil {
			return response{OK: false, Code: "invalid_backend_origin", Error: err.Error()}
		}
		key, canonical, err := decodeProfilePublicKey(req.ProfilePublicKey)
		if err != nil {
			return response{OK: false, Code: "invalid_profile_key", Error: err.Error()}
		}
		if entry, ok := m.trust.lookup(origin); ok {
			if entry.ProfilePublicKey != canonical {
				return response{OK: false, Code: "profile_trust_mismatch", Error: "后端 profile 公钥与已 pin 的不一致"}
			}
		} else {
			pinOrigin, pinKey = origin, canonical
		}
		verifyKey = key
	} else {
		if len(m.pubKey) != ed25519.PublicKeySize {
			return response{OK: false, Code: "profile_key_unavailable", Error: "profile 公钥未配置"}
		}
		verifyKey = m.pubKey
	}
	raw, err := base64.StdEncoding.DecodeString(req.Profile)
	if err != nil {
		return response{OK: false, Code: "invalid_profile", Error: "profile 编码无效"}
	}
	sig, err := base64.StdEncoding.DecodeString(req.Signature)
	if err != nil {
		return response{OK: false, Code: "invalid_signature", Error: "profile 签名编码无效"}
	}
	if !ed25519.Verify(verifyKey, raw, sig) {
		return response{OK: false, Code: "invalid_profile_signature", Error: "profile 签名校验失败"}
	}
	var p profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return response{OK: false, Code: "invalid_profile", Error: "profile JSON 无效"}
	}
	if err := validateProfile(&p); err != nil {
		return response{OK: false, Code: "invalid_profile", Error: err.Error()}
	}
	if pinOrigin != "" {
		if err := m.trust.pin(pinOrigin, pinKey); err != nil {
			return response{OK: false, Code: "trust_store_write_failed", Error: "无法保存 profile 信任"}
		}
	}

	if m.running() {
		stopped := m.stop()
		if stopped.Running {
			return response{OK: false, Error: "无法停止旧隧道"}
		}
	}
	if err := m.writeProfileConfig(p); err != nil {
		return response{OK: false, Error: "写入配置失败：" + err.Error()}
	}

	ip, _, _ := net.ParseCIDR(p.IPv4)
	m.mu.Lock()
	m.readyIP = ip.String()
	m.readyAddr = p.ReadyAddr
	m.credential = p.CredentialSecret
	m.mu.Unlock()

	return m.startCore(m.config)
}

func (m *manager) stop() response {
	m.mu.Lock()
	cmd := m.cmd
	m.mu.Unlock()
	if cmd == nil {
		return response{OK: true, Running: false, Ready: false}
	}

	pid := cmd.Process.Pid
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if !m.running() {
			return response{OK: true, Running: false, Ready: false, PID: pid}
		}
		time.Sleep(200 * time.Millisecond)
	}

	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
	time.Sleep(500 * time.Millisecond)
	return response{OK: true, Running: m.running(), Ready: m.ready(), PID: pid, Error: "已强制停止"}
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
		return response{OK: false, Code: "protocol_mismatch", Error: "客户端与 Helper 协议版本不兼容"}
	}
	if m.trust == nil {
		return response{OK: false, Code: "trust_store_unavailable", Error: "profile 信任库不可用"}
	}
	origin, err := normalizeBackendOrigin(req.BackendOrigin)
	if err != nil {
		return response{OK: false, Code: "invalid_backend_origin", Error: err.Error()}
	}
	if _, err := m.trust.reset(origin); err != nil {
		return response{OK: false, Code: "trust_store_write_failed", Error: "无法更新 profile 信任"}
	}
	return response{OK: true}
}

func (m *manager) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))

	if !peerAllowed(conn) {
		_ = json.NewEncoder(conn).Encode(response{OK: false, Error: "未授权的本地连接", Protocol: protocolVersion, Version: helperVersion})
		return
	}

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 4096), 65536)
	if !scanner.Scan() {
		return
	}

	var req request
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
		_ = json.NewEncoder(conn).Encode(response{OK: false, Error: "请求 JSON 无效", Protocol: protocolVersion, Version: helperVersion})
		return
	}

	var resp response
	switch strings.ToLower(strings.TrimSpace(req.Cmd)) {
	case "connect":
		resp = m.connect(req)
	case "stop", "disconnect":
		resp = m.stop()
	case "reset-trust":
		resp = m.resetTrust(req)
	case "status", "":
		resp = m.status()
	default:
		resp = response{OK: false, Error: "未知命令"}
	}
	resp.Protocol = protocolVersion
	resp.Version = helperVersion
	_ = json.NewEncoder(conn).Encode(resp)
}

func peerAllowed(conn net.Conn) bool {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return false
	}
	var cred *unix.Xucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	}); err != nil || credErr != nil || cred == nil {
		return false
	}
	uid := strconv.FormatUint(uint64(cred.Uid), 10)
	if uid == "0" {
		return true
	}
	if consoleUserUID() == uid {
		return true
	}
	output, err := exec.Command("/usr/bin/id", "-Gn", uid).Output()
	if err != nil {
		return false
	}
	for _, group := range strings.Fields(string(output)) {
		if group == "admin" {
			return true
		}
	}
	return false
}

func consoleUserUID() string {
	output, err := exec.Command("/usr/bin/stat", "-f", "%Su", "/dev/console").Output()
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(output))
	if name == "" || name == "root" || name == "loginwindow" || strings.HasPrefix(name, "_") {
		return ""
	}
	account, err := user.Lookup(name)
	if err != nil {
		return ""
	}
	return account.Uid
}

func main() {
	socketPath := flag.String("socket", "/var/run/binerp-helper.sock", "unix socket path")
	corePath := flag.String("core", "/usr/local/libexec/binerp/easytier-core", "easytier-core path")
	configPath := flag.String("config", "/usr/local/etc/binerp/client.toml", "client config path")
	logPath := flag.String("log", "/var/log/binerp-core.log", "core log path")
	helperLog := flag.String("helper-log", "/var/log/binerp-helper.log", "helper log path")
	groupName := flag.String("group", "staff", "unix socket group")
	pubKeyPath := flag.String("pubkey", "/usr/local/etc/binerp/profile_pubkey", "legacy ed25519 profile public key")
	trustPath := flag.String("trust", "/usr/local/etc/binerp/trust.json", "profile trust store path")
	flag.Parse()

	if f, err := os.OpenFile(*helperLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); err == nil {
		log.SetOutput(f)
		defer f.Close()
	}

	var pubKey ed25519.PublicKey
	if raw, err := os.ReadFile(*pubKeyPath); err == nil {
		if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw))); err == nil && len(decoded) == ed25519.PublicKeySize {
			pubKey = ed25519.PublicKey(decoded)
		} else if len(raw) == ed25519.PublicKeySize {
			pubKey = ed25519.PublicKey(raw)
		}
	}
	if len(pubKey) != ed25519.PublicKeySize {
		log.Printf("profile public key not loaded; connect will reject profiles")
	}

	trust, err := newTrustStore(*trustPath)
	if err != nil {
		log.Printf("trust store unavailable: %v", err)
		trust = nil
	}

	m := &manager{
		core:    *corePath,
		config:  *configPath,
		workDir: configDir(*configPath),
		logPath: *logPath,
		pubKey:  pubKey,
		trust:   trust,
		readyIP: "",
	}

	_ = os.Remove(*socketPath)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: *socketPath, Net: "unix"})
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	defer os.Remove(*socketPath)
	defer ln.Close()

	if err := os.Chmod(*socketPath, 0660); err != nil {
		log.Fatalf("chmod socket: %v", err)
	}
	if g, err := user.LookupGroup(*groupName); err == nil {
		if gid, err := strconv.Atoi(g.Gid); err == nil {
			if err := os.Chown(*socketPath, 0, gid); err != nil {
				log.Printf("chown socket: %v", err)
			}
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigCh
		m.stop()
		ln.Close()
		os.Remove(*socketPath)
		os.Exit(0)
	}()

	log.Printf("helper %s listening on %s (group=%s)", helperVersion, *socketPath, *groupName)
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			return
		}
		go m.handle(conn)
	}
}

func configDir(configPath string) string {
	if index := strings.LastIndex(configPath, "/"); index > 0 {
		return configPath[:index]
	}
	return "."
}
