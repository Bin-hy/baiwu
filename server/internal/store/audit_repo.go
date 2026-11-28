package store

import (
	"context"
	"database/sql"
	"strings"
)

type AuditFilter struct {
	ActorID  string
	Action   string
	TargetID string
	From     int64
	To       int64
	Limit    int
	Offset   int
}

func (s *Store) InsertAudit(ctx context.Context, a Audit) error {
	if a.CreatedAt == 0 {
		a.CreatedAt = now()
	}
	if a.DetailJSON == "" {
		a.DetailJSON = "{}"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO audits(created_at, actor_type, actor_id, action, target_type, target_id, network_id, result, detail_json, request_id)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.CreatedAt, a.ActorType, a.ActorID, a.Action, a.TargetType, a.TargetID, a.NetworkID, a.Result, a.DetailJSON, a.RequestID)
	return err
}

func (s *Store) ListAudits(ctx context.Context, f AuditFilter) ([]Audit, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	where := []string{"1=1"}
	args := []any{}
	if f.ActorID != "" {
		where = append(where, "actor_id = ?")
		args = append(args, f.ActorID)
	}
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, f.Action)
	}
	if f.TargetID != "" {
		where = append(where, "target_id = ?")
		args = append(args, f.TargetID)
	}
	if f.From > 0 {
		where = append(where, "created_at >= ?")
		args = append(args, f.From)
	}
	if f.To > 0 {
		where = append(where, "created_at <= ?")
		args = append(args, f.To)
	}
	args = append(args, f.Limit, f.Offset)
	query := `SELECT id, created_at, actor_type, actor_id, action, target_type, target_id, network_id, result, detail_json, request_id
		FROM audits WHERE ` + strings.Join(where, " AND ") + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var audits []Audit
	for rows.Next() {
		var a Audit
		var network sql.NullString
		if err := rows.Scan(&a.ID, &a.CreatedAt, &a.ActorType, &a.ActorID, &a.Action, &a.TargetType, &a.TargetID, &network, &a.Result, &a.DetailJSON, &a.RequestID); err != nil {
			return nil, err
		}
		if network.Valid {
			a.NetworkID = &network.String
		}
		audits = append(audits, a)
	}
	return audits, rows.Err()
}

func (s *Store) PurgeAuditsBefore(ctx context.Context, cutoff int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM audits WHERE created_at < ?`, cutoff)
	return err
}

func (s *Store) PurgeExpiredNonces(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM device_nonces WHERE expires_at <= ?`, now())
	return err
}
