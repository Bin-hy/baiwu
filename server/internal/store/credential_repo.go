package store

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) CreateCredential(ctx context.Context, c Credential) error {
	if c.CreatedAt == 0 {
		c.CreatedAt = now()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO credentials(id, network_id, device_id, status, expires_at, created_at, revoked_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)`, c.ID, c.NetworkID, c.DeviceID, c.Status, c.ExpiresAt, c.CreatedAt, c.RevokedAt)
	return err
}

func (s *Store) CredentialByID(ctx context.Context, id string) (Credential, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, network_id, device_id, status, expires_at, created_at, revoked_at
		FROM credentials WHERE id = ?`, id)
	var c Credential
	var revoked sql.NullInt64
	err := row.Scan(&c.ID, &c.NetworkID, &c.DeviceID, &c.Status, &c.ExpiresAt, &c.CreatedAt, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return Credential{}, ErrNotFound
	}
	if err != nil {
		return Credential{}, err
	}
	if revoked.Valid {
		c.RevokedAt = &revoked.Int64
	}
	return c, nil
}

func (s *Store) SetCredentialStatus(ctx context.Context, id, status string) error {
	var revoked any
	if status == "revoked" {
		revoked = now()
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE credentials SET status = ?, revoked_at = ? WHERE id = ?`, status, revoked, id)
	return err
}

func (s *Store) ListCredentials(ctx context.Context, networkID, deviceID string, limit int) ([]Credential, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	query := `SELECT id, network_id, device_id, status, expires_at, created_at, revoked_at FROM credentials WHERE 1=1`
	args := []any{}
	if networkID != "" {
		query += " AND network_id = ?"
		args = append(args, networkID)
	}
	if deviceID != "" {
		query += " AND device_id = ?"
		args = append(args, deviceID)
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var credentials []Credential
	for rows.Next() {
		var c Credential
		var revoked sql.NullInt64
		if err := rows.Scan(&c.ID, &c.NetworkID, &c.DeviceID, &c.Status, &c.ExpiresAt, &c.CreatedAt, &revoked); err != nil {
			return nil, err
		}
		if revoked.Valid {
			c.RevokedAt = &revoked.Int64
		}
		credentials = append(credentials, c)
	}
	return credentials, rows.Err()
}

func (s *Store) UseDeviceNonce(ctx context.Context, deviceID, nonce string, expiresAt int64) (bool, error) {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO device_nonces(device_id, nonce, expires_at) VALUES(?, ?, ?)`, deviceID, nonce, expiresAt)
	if err != nil {
		return false, nil
	}
	return true, nil
}
