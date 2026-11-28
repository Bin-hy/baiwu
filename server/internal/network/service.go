package network

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/binhy/binerp/server/internal/store"
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
var sshPattern = regexp.MustCompile(`^[A-Za-z0-9_.@:-]{1,128}$`)

type Service struct {
	Store *store.Store
}

func (s *Service) List(ctx context.Context) ([]store.Network, error) {
	return s.Store.ListNetworks(ctx)
}

func (s *Service) Create(ctx context.Context, n store.Network) (store.Network, error) {
	all, err := s.Store.ListNetworks(ctx)
	if err != nil {
		return store.Network{}, err
	}
	if err := Validate(n, all, ""); err != nil {
		return store.Network{}, err
	}
	return s.Store.CreateNetwork(ctx, n)
}

func (s *Service) Update(ctx context.Context, n store.Network) (store.Network, error) {
	all, err := s.Store.ListNetworks(ctx)
	if err != nil {
		return store.Network{}, err
	}
	if err := Validate(n, all, n.ID); err != nil {
		return store.Network{}, err
	}
	return s.Store.UpdateNetwork(ctx, n)
}

func Validate(n store.Network, all []store.Network, excludeID string) error {
	if strings.TrimSpace(n.DisplayName) == "" {
		return fmt.Errorf("display name is required")
	}
	if !namePattern.MatchString(n.NetworkName) {
		return fmt.Errorf("invalid network name")
	}
	if !namePattern.MatchString(n.GroupName) {
		return fmt.Errorf("invalid group name")
	}
	if !sshPattern.MatchString(n.AdminSSH) {
		return fmt.Errorf("invalid admin ssh target")
	}
	if strings.TrimSpace(n.AdminCLI) == "" || strings.ContainsAny(n.AdminCLI, "\n\r;|&$`") {
		return fmt.Errorf("invalid admin cli")
	}
	peers, err := ParsePeerURLs(n.PeerURLs)
	if err != nil || len(peers) == 0 {
		return fmt.Errorf("invalid peer urls")
	}
	prefix, err := netip.ParsePrefix(n.CIDR)
	if err != nil || !prefix.Addr().Is4() {
		return fmt.Errorf("invalid ipv4 cidr")
	}
	start, err := netip.ParseAddr(n.PoolStart)
	if err != nil || !start.Is4() || !prefix.Contains(start) {
		return fmt.Errorf("invalid pool start")
	}
	end, err := netip.ParseAddr(n.PoolEnd)
	if err != nil || !end.Is4() || !prefix.Contains(end) {
		return fmt.Errorf("invalid pool end")
	}
	if start.Compare(end) > 0 {
		return fmt.Errorf("pool start is after pool end")
	}
	if _, _, err := net.SplitHostPort(n.ReadyAddr); err != nil {
		return fmt.Errorf("invalid ready address")
	}
	for _, other := range all {
		if other.ID == excludeID {
			continue
		}
		if other.NetworkName == n.NetworkName {
			return fmt.Errorf("network name already exists")
		}
		otherStart, err1 := netip.ParseAddr(other.PoolStart)
		otherEnd, err2 := netip.ParseAddr(other.PoolEnd)
		if err1 != nil || err2 != nil {
			continue
		}
		if rangesOverlap(start, end, otherStart, otherEnd) {
			return fmt.Errorf("ip pool overlaps network %s", other.DisplayName)
		}
	}
	return nil
}

func ParsePeerURLs(raw string) ([]string, error) {
	var peers []string
	if err := json.Unmarshal([]byte(raw), &peers); err != nil {
		return nil, err
	}
	for _, peer := range peers {
		u, err := url.Parse(peer)
		if err != nil || u.Host == "" || u.Port() == "" {
			return nil, fmt.Errorf("invalid peer url")
		}
		switch u.Scheme {
		case "tcp", "udp", "ws", "wss", "quic", "wg":
		default:
			return nil, fmt.Errorf("unsupported peer scheme")
		}
	}
	return peers, nil
}

func rangesOverlap(aStart, aEnd, bStart, bEnd netip.Addr) bool {
	return aStart.Compare(bEnd) <= 0 && bStart.Compare(aEnd) <= 0
}
