package main

const (
	protocolVersion  = 2
	serviceVersion   = "0.4.1"
	pipeName         = `\\.\pipe\baiwu-service`
	localListener    = 13020
	localRPCPortal   = "127.0.0.1:15889"
	serviceName      = "BAIWUService"
	serviceDisplay   = "BAIWU Service"
	maxRequestBytes  = 256 * 1024
	connectWaitLimit = 20
)

type request struct {
	Protocol         int    `json:"protocol"`
	Cmd              string `json:"cmd"`
	BackendOrigin    string `json:"backend_origin,omitempty"`
	ProfilePublicKey string `json:"profile_public_key,omitempty"`
	Profile          string `json:"profile,omitempty"`
	Signature        string `json:"signature,omitempty"`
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
