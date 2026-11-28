package store

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) CreateNetwork(ctx context.Context, n Network) (Network, error) {
	nowUnix := now()
	if n.ID == "" {
		n.ID = newID()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO networks(id, display_name, network_name, peer_urls, admin_ssh, admin_cli,
		group_name, cidr, pool_start, pool_end, ready_addr, enabled, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.DisplayName, n.NetworkName, n.PeerURLs, n.AdminSSH, n.AdminCLI,
		n.GroupName, n.CIDR, n.PoolStart, n.PoolEnd, n.ReadyAddr, boolInt(n.Enabled), nowUnix, nowUnix)
	if err != nil {
		return Network{}, err
	}
	return s.NetworkByID(ctx, n.ID)
}

func (s *Store) NetworkByID(ctx context.Context, id string) (Network, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, display_name, network_name, peer_urls, admin_ssh, admin_cli,
		group_name, cidr, pool_start, pool_end, ready_addr, enabled, created_at, updated_at
		FROM networks WHERE id = ?`, id)
	return scanNetwork(row)
}

func (s *Store) NetworkByName(ctx context.Context, name string) (Network, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, display_name, network_name, peer_urls, admin_ssh, admin_cli,
		group_name, cidr, pool_start, pool_end, ready_addr, enabled, created_at, updated_at
		FROM networks WHERE network_name = ?`, name)
	return scanNetwork(row)
}

func scanNetwork(row interface{ Scan(...any) error }) (Network, error) {
	var n Network
	var enabled int
	err := row.Scan(&n.ID, &n.DisplayName, &n.NetworkName, &n.PeerURLs, &n.AdminSSH, &n.AdminCLI,
		&n.GroupName, &n.CIDR, &n.PoolStart, &n.PoolEnd, &n.ReadyAddr, &enabled, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Network{}, ErrNotFound
	}
	if err != nil {
		return Network{}, err
	}
	n.Enabled = enabled != 0
	return n, nil
}

func (s *Store) ListNetworks(ctx context.Context) ([]Network, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name, network_name, peer_urls, admin_ssh, admin_cli,
		group_name, cidr, pool_start, pool_end, ready_addr, enabled, created_at, updated_at
		FROM networks ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var networks []Network
	for rows.Next() {
		var n Network
		var enabled int
		if err := rows.Scan(&n.ID, &n.DisplayName, &n.NetworkName, &n.PeerURLs, &n.AdminSSH, &n.AdminCLI,
			&n.GroupName, &n.CIDR, &n.PoolStart, &n.PoolEnd, &n.ReadyAddr, &enabled, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.Enabled = enabled != 0
		networks = append(networks, n)
	}
	return networks, rows.Err()
}

func (s *Store) UpdateNetwork(ctx context.Context, n Network) (Network, error) {
	_, err := s.DB.ExecContext(ctx, `UPDATE networks SET display_name=?, network_name=?, peer_urls=?, admin_ssh=?,
		admin_cli=?, group_name=?, cidr=?, pool_start=?, pool_end=?, ready_addr=?, enabled=?, updated_at=?
		WHERE id=?`,
		n.DisplayName, n.NetworkName, n.PeerURLs, n.AdminSSH, n.AdminCLI, n.GroupName, n.CIDR,
		n.PoolStart, n.PoolEnd, n.ReadyAddr, boolInt(n.Enabled), now(), n.ID)
	if err != nil {
		return Network{}, err
	}
	return s.NetworkByID(ctx, n.ID)
}

func (s *Store) DeleteNetwork(ctx context.Context, id string) error {
	var devices int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM devices WHERE network_id = ?`, id).Scan(&devices); err != nil {
		return err
	}
	if devices > 0 {
		return ErrNetworkInUse
	}
	result, err := s.DB.ExecContext(ctx, `DELETE FROM networks WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

var ErrNetworkInUse = errors.New("network has devices")

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
