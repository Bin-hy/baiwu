//go:build linux

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

type loginSession struct {
	ID   string
	UID  uint32
	User string
	Seat string
	Path dbus.ObjectPath
}

type seatSessionCache struct {
	mu      sync.Mutex
	checked time.Time
	active  map[uint32]bool
}

var seatSessions = &seatSessionCache{}

func (c *seatSessionCache) activeUser(uid uint32) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.checked) >= 10*time.Second {
		c.active = queryActiveSeatUsers()
		c.checked = time.Now()
	}
	return c.active[uid]
}

func queryActiveSeatUsers() map[uint32]bool {
	active := map[uint32]bool{}
	conn, err := dbus.SystemBus()
	if err != nil {
		log.Printf("logind unavailable: %v", err)
		return active
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var sessions []loginSession
	obj := conn.Object("org.freedesktop.login1", dbus.ObjectPath("/org/freedesktop/login1"))
	if err := obj.CallWithContext(ctx, "org.freedesktop.login1.Manager.ListSessions", 0).Store(&sessions); err != nil {
		log.Printf("logind list sessions: %v", err)
		return active
	}
	for _, session := range sessions {
		if session.Seat != "seat0" {
			continue
		}
		sessionObj := conn.Object("org.freedesktop.login1", session.Path)
		activeValue, err := sessionObj.GetProperty("org.freedesktop.login1.Session.Active")
		if err != nil {
			continue
		}
		isActive, _ := activeValue.Value().(bool)
		if !isActive {
			continue
		}
		remoteValue, err := sessionObj.GetProperty("org.freedesktop.login1.Session.Remote")
		if err == nil {
			if isRemote, _ := remoteValue.Value().(bool); isRemote {
				continue
			}
		}
		active[session.UID] = true
	}
	return active
}

func userInGroup(uid uint32, group string) bool {
	account, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return false
	}
	groups, err := account.GroupIds()
	if err != nil {
		return false
	}
	for _, gid := range groups {
		g, err := user.LookupGroupId(gid)
		if err != nil {
			continue
		}
		if g.Name == group {
			return true
		}
	}
	return false
}

func defaultAuthorize(uid uint32) bool {
	if uid == 0 {
		return true
	}
	if userInGroup(uid, "sudo") || userInGroup(uid, "adm") {
		return true
	}
	return seatSessions.activeUser(uid)
}

type socketServer struct {
	manager   *manager
	listener  *net.UnixListener
	path      string
	mu        sync.Mutex
	stopping  bool
	authorize func(uid uint32) bool
}

func listenSocket(m *manager, path string) (*socketServer, error) {
	return listenSocketAuth(m, path, defaultAuthorize)
}

func listenSocketAuth(m *manager, path string, authorize func(uid uint32) bool) (*socketServer, error) {
	if path == "" {
		path = socketPath
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	_ = os.Remove(path)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0666); err != nil {
		_ = listener.Close()
		_ = os.Remove(path)
		return nil, err
	}
	server := &socketServer{manager: m, listener: listener, path: path, authorize: authorize}
	go server.serve()
	return server, nil
}

func (s *socketServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			s.mu.Lock()
			stopping := s.stopping
			s.mu.Unlock()
			if stopping {
				return
			}
			log.Printf("socket accept: %v", err)
			continue
		}
		go s.handle(conn)
	}
}

func peerUID(conn net.Conn) (uint32, bool) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, false
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return 0, false
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil || credErr != nil || cred == nil {
		return 0, false
	}
	return cred.Uid, true
}

func (s *socketServer) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))

	uid, ok := peerUID(conn)
	if !ok || s.authorize == nil || !s.authorize(uid) {
		return
	}

	limited := io.LimitReader(conn, maxRequestBytes+1)
	line, err := bufio.NewReader(limited).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return
	}
	if len(line) > maxRequestBytes {
		writeResponse(conn, response{OK: false, Code: "request_too_large", Error: "request too large"})
		return
	}
	var req request
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &req); err != nil {
		writeResponse(conn, response{OK: false, Code: "invalid_request", Error: "invalid request JSON"})
		return
	}
	writeResponse(conn, s.manager.dispatch(req))
}

func writeResponse(conn net.Conn, resp response) {
	resp.Protocol = protocolVersion
	resp.Version = serviceVersion
	_ = json.NewEncoder(conn).Encode(resp)
}

func (s *socketServer) Close() {
	s.mu.Lock()
	s.stopping = true
	s.mu.Unlock()
	_ = s.listener.Close()
	_ = os.Remove(s.path)
}
