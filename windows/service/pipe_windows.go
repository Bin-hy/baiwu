//go:build windows

package main

import (
	"bufio"
	"encoding/json"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
)

const pipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;IU)"

type pipeServer struct {
	manager  *manager
	listener net.Listener
	mu       sync.Mutex
	stopping bool
}

func listenPipe(m *manager) (*pipeServer, error) {
	listener, err := winio.ListenPipe(pipeName, &winio.PipeConfig{SecurityDescriptor: pipeSDDL})
	if err != nil {
		return nil, err
	}
	server := &pipeServer{manager: m, listener: listener}
	go server.serve()
	return server, nil
}

func (s *pipeServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			s.mu.Lock()
			stopping := s.stopping
			s.mu.Unlock()
			if stopping {
				return
			}
			log.Printf("pipe accept: %v", err)
			continue
		}
		go s.handle(conn)
	}
}

func (s *pipeServer) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))
	reader := bufio.NewReaderSize(conn, 4096)
	line, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	if len(line) > maxRequestBytes {
		_ = json.NewEncoder(conn).Encode(response{OK: false, Code: "request_too_large", Error: "request too large", Protocol: protocolVersion, Version: serviceVersion})
		return
	}
	var req request
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &req); err != nil {
		_ = json.NewEncoder(conn).Encode(response{OK: false, Code: "invalid_request", Error: "invalid request JSON", Protocol: protocolVersion, Version: serviceVersion})
		return
	}
	resp := s.manager.dispatch(req)
	resp.Protocol = protocolVersion
	resp.Version = serviceVersion
	_ = json.NewEncoder(conn).Encode(resp)
}

func (s *pipeServer) Close() {
	s.mu.Lock()
	s.stopping = true
	s.mu.Unlock()
	_ = s.listener.Close()
}
