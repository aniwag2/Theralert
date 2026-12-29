package models

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// CreateEvent inserts an event and returns it.
func (s *Store) CreateEvent(ctx context.Context, e *Event) (*Event, error) {
	err := s.pool.QueryRow(ctx,
		`INSERT INTO events (org_id, group_id, category, title, description, starts_at, ends_at, recurrence, created_by)
		 VALUES ($1,NULLIF($2::bigint,0),$3,$4,$5,$6,$7,$8,$9)
		 RETURNING id, created_at`,
		e.OrgID, e.GroupID, e.Category, e.Title, e.Description, e.StartsAt, e.EndsAt, e.Recurrence, e.CreatedBy,
	).Scan(&e.ID, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	return e, nil
}

// EventsForCalendar returns events relevant to a [from,to] window for a group, or
// for the facility calendar when groupID is 0:
// non-recurring events that start within the window, plus all weekly-recurring
// events whose first occurrence is on or before the window end (expanded in code).
func (s *Store) EventsForCalendar(ctx context.Context, orgID, groupID int64, from, to time.Time) ([]Event, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, org_id, COALESCE(group_id, 0), category, title, description, starts_at, ends_at, recurrence, created_by, created_at
		 FROM events
		 WHERE org_id = $1 AND group_id IS NOT DISTINCT FROM NULLIF($2::bigint, 0)
		   AND (
		     (recurrence = 'none' AND starts_at >= $3 AND starts_at < $4)
		     OR (recurrence = 'weekly' AND starts_at < $4)
		   )
		 ORDER BY starts_at`, orgID, groupID, from, to)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// RecentEvents returns the most recent events for a group or the facility calendar (activity feed).
func (s *Store) RecentEvents(ctx context.Context, orgID, groupID int64, limit int) ([]Event, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, org_id, COALESCE(group_id, 0), category, title, description, starts_at, ends_at, recurrence, created_by, created_at
		 FROM events
		 WHERE org_id = $1 AND group_id IS NOT DISTINCT FROM NULLIF($2::bigint, 0)
		 ORDER BY created_at DESC LIMIT $3`, orgID, groupID, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// EventByID returns an event scoped to an org.
func (s *Store) EventByID(ctx context.Context, orgID, id int64) (*Event, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, org_id, COALESCE(group_id, 0), category, title, description, starts_at, ends_at, recurrence, created_by, created_at
		 FROM events WHERE id = $1 AND org_id = $2`, id, orgID)
	if err != nil {
		return nil, err
	}
	events, err := scanEvents(rows)
	if err != nil {
		return nil, err
	}
	if len(events) == 0 {
		return nil, ErrNotFound
	}
	return &events[0], nil
}

// UpdateEvent saves an event's editable fields.
func (s *Store) UpdateEvent(ctx context.Context, e *Event) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE events SET category = $3, title = $4, description = $5, starts_at = $6, recurrence = $7
		 WHERE id = $1 AND org_id = $2`,
		e.ID, e.OrgID, e.Category, e.Title, e.Description, e.StartsAt, e.Recurrence)
	return err
}

// DeleteEvent removes an event scoped to an org.
func (s *Store) DeleteEvent(ctx context.Context, orgID, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM events WHERE id = $1 AND org_id = $2`, id, orgID)
	return err
}

func scanEvents(rows pgx.Rows) ([]Event, error) {
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.OrgID, &e.GroupID, &e.Category, &e.Title, &e.Description,
			&e.StartsAt, &e.EndsAt, &e.Recurrence, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
