package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("not found")
var ErrOIDCAlreadyBound = errors.New("oidc identity already bound")

func (s *Store) SeedAdmin(ctx context.Context, username, passwordHash string) (bool, error) {
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM admins`).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	if passwordHash == "" {
		return false, fmt.Errorf("admin seed password hash is required")
	}
	id := uuid.NewString()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO admins(id, username, password_hash, must_change_password, status, created_at)
		VALUES(?, ?, ?, 1, 'active', ?)`, id, username, passwordHash, now())
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) AdminByUsername(ctx context.Context, username string) (Admin, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, username, password_hash, oidc_sub, must_change_password, status, created_at, last_login_at
		FROM admins WHERE username = ?`, username)
	return scanAdmin(row)
}

func (s *Store) AdminByID(ctx context.Context, id string) (Admin, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, username, password_hash, oidc_sub, must_change_password, status, created_at, last_login_at
		FROM admins WHERE id = ?`, id)
	return scanAdmin(row)
}

func scanAdmin(row interface{ Scan(...any) error }) (Admin, error) {
	var a Admin
	var mustChange int
	var lastLogin sql.NullInt64
	var oidc sql.NullString
	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &oidc, &mustChange, &a.Status, &a.CreatedAt, &lastLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return Admin{}, ErrNotFound
	}
	if err != nil {
		return Admin{}, err
	}
	a.MustChangePassword = mustChange != 0
	if oidc.Valid {
		a.OIDCSub = &oidc.String
	}
	if lastLogin.Valid {
		a.LastLoginAt = &lastLogin.Int64
	}
	return a, nil
}

func (s *Store) UpdateAdminLogin(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE admins SET last_login_at = ? WHERE id = ?`, now(), id)
	return err
}

func (s *Store) UpdateAdminPassword(ctx context.Context, id, hash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE admins SET password_hash = ?, must_change_password = 0 WHERE id = ?`, hash, id)
	return err
}

func (s *Store) SetAdminOIDC(ctx context.Context, id string, sub *string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE admins SET oidc_sub = ? WHERE id = ?`, sub, id)
	return err
}

func (s *Store) BindAdminOIDC(ctx context.Context, id, sub string) error {
	existing, err := s.AdminByOIDCSub(ctx, sub)
	if err == nil && existing.ID != id {
		return ErrOIDCAlreadyBound
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE admins SET oidc_sub = ? WHERE id = ?`, sub, id)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrOIDCAlreadyBound
	}
	return err
}

func (s *Store) AdminByOIDCSub(ctx context.Context, sub string) (Admin, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, username, password_hash, oidc_sub, must_change_password, status, created_at, last_login_at
		FROM admins WHERE oidc_sub = ?`, sub)
	return scanAdmin(row)
}

func (s *Store) CreateAdminSession(ctx context.Context, adminID, tokenHash, csrf string, expiresAt int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO admin_sessions(id, admin_id, token_hash, csrf_token, expires_at, created_at)
		VALUES(?, ?, ?, ?, ?, ?)`, uuid.NewString(), adminID, tokenHash, csrf, expiresAt, now())
	return err
}

func (s *Store) AdminBySessionTokenHash(ctx context.Context, tokenHash string) (Admin, AdminSession, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT a.id, a.username, a.password_hash, a.oidc_sub, a.must_change_password, a.status, a.created_at, a.last_login_at,
		s.id, s.admin_id, s.token_hash, s.csrf_token, s.expires_at, s.created_at, s.revoked_at
		FROM admin_sessions s JOIN admins a ON a.id = s.admin_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL AND s.expires_at > ?`, tokenHash, time.Now().Unix())
	var a Admin
	var mustChange int
	var lastLogin sql.NullInt64
	var oidc sql.NullString
	var sess AdminSession
	var revoked sql.NullInt64
	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &oidc, &mustChange, &a.Status, &a.CreatedAt, &lastLogin,
		&sess.ID, &sess.AdminID, &sess.TokenHash, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return Admin{}, AdminSession{}, ErrNotFound
	}
	if err != nil {
		return Admin{}, AdminSession{}, err
	}
	a.MustChangePassword = mustChange != 0
	if oidc.Valid {
		a.OIDCSub = &oidc.String
	}
	if lastLogin.Valid {
		a.LastLoginAt = &lastLogin.Int64
	}
	if revoked.Valid {
		sess.RevokedAt = &revoked.Int64
	}
	return a, sess, nil
}

func (s *Store) RevokeAdminSession(ctx context.Context, tokenHash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE admin_sessions SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`, now(), tokenHash)
	return err
}

func (s *Store) RevokeAdminSessionsForAdmin(ctx context.Context, adminID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE admin_sessions SET revoked_at = ? WHERE admin_id = ? AND revoked_at IS NULL`, now(), adminID)
	return err
}

func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM admin_sessions WHERE expires_at <= ?`, now()); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM user_sessions WHERE expires_at <= ?`, now())
	return err
}

func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM admins`).Scan(&count)
	return count, err
}
