package store

import (
	"context"
	"database/sql"
	"errors"
)

type DeviceFilter struct {
	UserID    string
	NetworkID string
	Status    string
	Limit     int
	Offset    int
}

func (s *Store) CreateDevice(ctx context.Context, d Device) (Device, error) {
	if d.ID == "" {
		d.ID = newID()
	}
	nowUnix := now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO devices(id, user_id, public_key, platform, name, status, network_id, ipv4,
		credential_id, credential_expires_at, last_seen_at, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.UserID, d.PublicKey, d.Platform, d.Name, d.Status, d.NetworkID, d.IPv4,
		d.CredentialID, d.CredentialExpiresAt, d.LastSeenAt, nowUnix, nowUnix)
	if err != nil {
		return Device{}, err
	}
	return s.DeviceByID(ctx, d.ID)
}

func (s *Store) DeviceByID(ctx context.Context, id string) (Device, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, user_id, public_key, platform, name, status, network_id, ipv4,
		credential_id, credential_expires_at, last_seen_at, created_at, updated_at FROM devices WHERE id = ?`, id)
	return scanDevice(row)
}

func (s *Store) DeviceByUserPublicKey(ctx context.Context, userID, publicKey string) (Device, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, user_id, public_key, platform, name, status, network_id, ipv4,
		credential_id, credential_expires_at, last_seen_at, created_at, updated_at FROM devices
		WHERE user_id = ? AND public_key = ?`, userID, publicKey)
	return scanDevice(row)
}

func scanDevice(row interface{ Scan(...any) error }) (Device, error) {
	var d Device
	var networkID, ipv4, credentialID sql.NullString
	var expiresAt, lastSeen sql.NullInt64
	err := row.Scan(&d.ID, &d.UserID, &d.PublicKey, &d.Platform, &d.Name, &d.Status, &networkID, &ipv4,
		&credentialID, &expiresAt, &lastSeen, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, err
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
	return d, nil
}

func (s *Store) ListDevices(ctx context.Context, f DeviceFilter) ([]Device, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	query := `SELECT id, user_id, public_key, platform, name, status, network_id, ipv4,
		credential_id, credential_expires_at, last_seen_at, created_at, updated_at FROM devices WHERE 1=1`
	args := []any{}
	if f.UserID != "" {
		query += " AND user_id = ?"
		args = append(args, f.UserID)
	}
	if f.NetworkID != "" {
		query += " AND network_id = ?"
		args = append(args, f.NetworkID)
	}
	if f.Status != "" {
		query += " AND status = ?"
		args = append(args, f.Status)
	}
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, f.Limit, f.Offset)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var devices []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

func (s *Store) DevicesByNetwork(ctx context.Context, networkID string) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, user_id, public_key, platform, name, status, network_id, ipv4,
		credential_id, credential_expires_at, last_seen_at, created_at, updated_at FROM devices
		WHERE network_id = ?`, networkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var devices []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

func (s *Store) UpdateDeviceNetworkIP(ctx context.Context, id, networkID, ipv4 string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE devices SET network_id = ?, ipv4 = ?, updated_at = ? WHERE id = ?`, networkID, ipv4, now(), id)
	return err
}

func (s *Store) UpdateDeviceStatus(ctx context.Context, id, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE devices SET status = ?, updated_at = ? WHERE id = ?`, status, now(), id)
	return err
}

func (s *Store) SetDeviceCredential(ctx context.Context, id, credentialID string, expiresAt int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE devices SET credential_id = ?, credential_expires_at = ?, updated_at = ? WHERE id = ?`,
		credentialID, expiresAt, now(), id)
	return err
}

func (s *Store) ClearDeviceCredential(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE devices SET credential_id = NULL, credential_expires_at = NULL, updated_at = ? WHERE id = ?`, now(), id)
	return err
}

func (s *Store) UpdateDeviceLastSeen(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE devices SET last_seen_at = ?, updated_at = ? WHERE id = ?`, now(), now(), id)
	return err
}

func (s *Store) SetDevicesStatusForUser(ctx context.Context, userID, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE devices SET status = ?, updated_at = ? WHERE user_id = ?`, status, now(), userID)
	return err
}

func (s *Store) CountDevicesByNetwork(ctx context.Context, networkID string) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM devices WHERE network_id = ?`, networkID).Scan(&count)
	return count, err
}
