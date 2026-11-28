package store

import (
	"context"
	"database/sql"
)

type DeviceAdmin struct {
	Device
	Username string
	Email    string
}

func (s *Store) ListDevicesAdmin(ctx context.Context, f DeviceFilter) ([]DeviceAdmin, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	query := `SELECT d.id, d.user_id, d.public_key, d.platform, d.name, d.status, d.network_id, d.ipv4,
		d.credential_id, d.credential_expires_at, d.last_seen_at, d.created_at, d.updated_at,
		u.username, u.email
		FROM devices d JOIN users u ON u.id = d.user_id WHERE 1=1`
	args := []any{}
	if f.UserID != "" {
		query += " AND d.user_id = ?"
		args = append(args, f.UserID)
	}
	if f.NetworkID != "" {
		query += " AND d.network_id = ?"
		args = append(args, f.NetworkID)
	}
	if f.Status != "" {
		query += " AND d.status = ?"
		args = append(args, f.Status)
	}
	query += " ORDER BY d.created_at DESC LIMIT ? OFFSET ?"
	args = append(args, f.Limit, f.Offset)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var devices []DeviceAdmin
	for rows.Next() {
		var d Device
		var networkID, ipv4, credentialID sql.NullString
		var expiresAt, lastSeen sql.NullInt64
		var item DeviceAdmin
		if err := rows.Scan(&d.ID, &d.UserID, &d.PublicKey, &d.Platform, &d.Name, &d.Status, &networkID, &ipv4,
			&credentialID, &expiresAt, &lastSeen, &d.CreatedAt, &d.UpdatedAt, &item.Username, &item.Email); err != nil {
			return nil, err
		}
		if networkID.Valid {
			d.NetworkID = &networkID.String
		}
		if ipv4.Valid {
			d.IPv4 = &ipv4.String
		}
		if credentialID.Valid {
			d.CredentialID = &credentialID.String
		}
		if expiresAt.Valid {
			d.CredentialExpiresAt = &expiresAt.Int64
		}
		if lastSeen.Valid {
			d.LastSeenAt = &lastSeen.Int64
		}
		item.Device = d
		devices = append(devices, item)
	}
	return devices, rows.Err()
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&count)
	return count, err
}

func (s *Store) CountNetworks(ctx context.Context) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM networks`).Scan(&count)
	return count, err
}

func (s *Store) CountDevices(ctx context.Context) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM devices`).Scan(&count)
	return count, err
}

func (s *Store) CountOnlineDevices(ctx context.Context, since int64) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM devices WHERE last_seen_at >= ?`, since).Scan(&count)
	return count, err
}

func (s *Store) CountExpiringCredentials(ctx context.Context, until int64) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM devices WHERE credential_expires_at IS NOT NULL AND credential_expires_at <= ?`, until).Scan(&count)
	return count, err
}
