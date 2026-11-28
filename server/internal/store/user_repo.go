package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

func (s *Store) UpsertUserByOIDC(ctx context.Context, sub, username, email string) (User, error) {
	nowUnix := now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO users(id, oidc_sub, username, email, status, created_at, last_login_at)
		VALUES(?, ?, ?, ?, 'active', ?, ?)
		ON CONFLICT(oidc_sub) DO UPDATE SET
			username = excluded.username,
			email = excluded.email,
			last_login_at = excluded.last_login_at`, uuid.NewString(), sub, username, email, nowUnix, nowUnix)
	if err != nil {
		return User{}, err
	}
	return s.UserByOIDCSub(ctx, sub)
}

func (s *Store) UserByOIDCSub(ctx context.Context, sub string) (User, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, oidc_sub, username, email, status, created_at, last_login_at FROM users WHERE oidc_sub = ?`, sub)
	return scanUser(row)
}

func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, oidc_sub, username, email, status, created_at, last_login_at FROM users WHERE id = ?`, id)
	return scanUser(row)
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var lastLogin sql.NullInt64
	err := row.Scan(&u.ID, &u.OIDCSub, &u.Username, &u.Email, &u.Status, &u.CreatedAt, &lastLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if lastLogin.Valid {
		u.LastLoginAt = &lastLogin.Int64
	}
	return u, nil
}

func (s *Store) ListUsers(ctx context.Context, limit, offset int) ([]User, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, oidc_sub, username, email, status, created_at, last_login_at
		FROM users ORDER BY created_at DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		var u User
		var lastLogin sql.NullInt64
		if err := rows.Scan(&u.ID, &u.OIDCSub, &u.Username, &u.Email, &u.Status, &u.CreatedAt, &lastLogin); err != nil {
			return nil, err
		}
		if lastLogin.Valid {
			u.LastLoginAt = &lastLogin.Int64
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) SetUserStatus(ctx context.Context, id, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET status = ? WHERE id = ?`, status, id)
	return err
}

func (s *Store) CreateUserSession(ctx context.Context, userID, tokenHash string, expiresAt int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO user_sessions(id, user_id, token_hash, expires_at, created_at)
		VALUES(?, ?, ?, ?, ?)`, uuid.NewString(), userID, tokenHash, expiresAt, now())
	return err
}

func (s *Store) UserBySessionTokenHash(ctx context.Context, tokenHash string) (User, UserSession, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT u.id, u.oidc_sub, u.username, u.email, u.status, u.created_at, u.last_login_at,
		s.id, s.user_id, s.device_id, s.token_hash, s.expires_at, s.created_at, s.revoked_at
		FROM user_sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL AND s.expires_at > ?`, tokenHash, now())
	var u User
	var lastLogin sql.NullInt64
	var sess UserSession
	var device sql.NullString
	var revoked sql.NullInt64
	err := row.Scan(&u.ID, &u.OIDCSub, &u.Username, &u.Email, &u.Status, &u.CreatedAt, &lastLogin,
		&sess.ID, &sess.UserID, &device, &sess.TokenHash, &sess.ExpiresAt, &sess.CreatedAt, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, UserSession{}, ErrNotFound
	}
	if err != nil {
		return User{}, UserSession{}, err
	}
	if lastLogin.Valid {
		u.LastLoginAt = &lastLogin.Int64
	}
	if device.Valid {
		sess.DeviceID = &device.String
	}
	if revoked.Valid {
		sess.RevokedAt = &revoked.Int64
	}
	return u, sess, nil
}

func (s *Store) RevokeUserSession(ctx context.Context, tokenHash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE user_sessions SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`, now(), tokenHash)
	return err
}

func (s *Store) RevokeUserSessionsForUser(ctx context.Context, userID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE user_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now(), userID)
	return err
}

func (s *Store) BindUserSessionDevice(ctx context.Context, sessionID, deviceID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE user_sessions SET device_id = ? WHERE id = ?`, deviceID, sessionID)
	return err
}
