package models

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const requestSelect = `SELECT r.id, r.org_id, r.group_id, r.user_id, r.title, r.details, r.status,
	        r.admin_note, r.decided_at, r.created_at,
	        u.name, COALESCE(g.name, ''), g.patient_id, COALESCE(p.name, ''), COALESCE(d.name, '')
	 FROM requests r
	 JOIN users u ON u.id = r.user_id
	 LEFT JOIN groups g ON g.id = r.group_id
	 LEFT JOIN users p ON p.id = g.patient_id
	 LEFT JOIN users d ON d.id = r.decided_by `

// CreateRequest stores a new pending request.
func (s *Store) CreateRequest(ctx context.Context, orgID, userID int64, groupID *int64, title, details string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO requests (org_id, user_id, group_id, title, details) VALUES ($1,$2,$3,$4,$5)`,
		orgID, userID, groupID, title, details)
	return err
}

// PendingRequests returns an org's undecided requests, oldest first.
func (s *Store) PendingRequests(ctx context.Context, orgID int64) ([]Request, error) {
	return s.requests(ctx, `WHERE r.org_id = $1 AND r.status = 'pending' ORDER BY r.created_at, r.id`, orgID)
}

// DecidedRequests returns an org's most recently decided requests.
func (s *Store) DecidedRequests(ctx context.Context, orgID int64, limit int) ([]Request, error) {
	return s.requests(ctx, `WHERE r.org_id = $1 AND r.status <> 'pending' ORDER BY r.decided_at DESC LIMIT $2`, orgID, limit)
}

// RequestsByUser returns the requests a family member has sent, newest first.
func (s *Store) RequestsByUser(ctx context.Context, userID int64, limit int) ([]Request, error) {
	return s.requests(ctx, `WHERE r.user_id = $1 ORDER BY r.created_at DESC, r.id DESC LIMIT $2`, userID, limit)
}

// DecideRequest approves or declines a pending request and returns it. It
// returns ErrNotFound if the request isn't in the org or was already decided.
func (s *Store) DecideRequest(ctx context.Context, orgID, id, adminID int64, status, note string) (*Request, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE requests SET status = $4, admin_note = $5, decided_by = $3, decided_at = now()
		 WHERE id = $1 AND org_id = $2 AND status = 'pending'`,
		id, orgID, adminID, status, note)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	out, err := s.requests(ctx, `WHERE r.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return &out[0], nil
}

func (s *Store) requests(ctx context.Context, where string, args ...any) ([]Request, error) {
	rows, err := s.pool.Query(ctx, requestSelect+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) {
		var q Request
		err := row.Scan(&q.ID, &q.OrgID, &q.GroupID, &q.UserID, &q.Title, &q.Details, &q.Status,
			&q.AdminNote, &q.DecidedAt, &q.CreatedAt, &q.UserName, &q.GroupName, &q.PatientID, &q.PatientName, &q.DecidedByName)
		return q, err
	})
}
