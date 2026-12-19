package events

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrTeamCapacity = errors.New("all team places are filled")
	ErrTeamName     = errors.New("choose a team name of 1–60 characters that nobody else is using in this competition")
	ErrTeam         = errors.New("team not found")
	ErrScore        = errors.New("scores must be between 0 and 1,000,000 and can only be recorded after the competition starts")
)

type Team struct {
	ID    int64
	Name  string
	Score *int
	Rank  int
}

func (s *Store) RegisterTeam(ctx context.Context, event int64, captain, name string, now time.Time) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return 0, ErrTeamName
	}
	name = strings.Join(strings.Fields(name), " ")
	key := strings.ToLower(name)
	var id int64
	err := s.transact(ctx, func(tx *sql.Tx) error {
		var starts int64
		var cancelled bool
		var capacity, registered int
		err := tx.QueryRowContext(ctx, `SELECT starts_at, cancelled, capacity,
			(SELECT count(*) FROM teams WHERE event_id=events.id)
			FROM events WHERE id=? AND kind='competition'`, event).Scan(&starts, &cancelled, &capacity, &registered)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEvent
		}
		if err != nil {
			return err
		}
		if cancelled || starts <= now.Unix() {
			return ErrClosed
		}
		var current string
		switch err := tx.QueryRowContext(ctx, "SELECT id, name FROM teams WHERE event_id=? AND captain_id=?", event, captain).Scan(&id, &current); {
		case err == nil && current == name:
			return nil
		case err == nil:
		case !errors.Is(err, sql.ErrNoRows):
			return err
		case registered >= capacity:
			return ErrTeamCapacity
		}
		var duplicate bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM teams WHERE event_id=? AND name_key=? AND captain_id<>?)", event, key, captain).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return ErrTeamName
		}
		return tx.QueryRowContext(ctx, `INSERT INTO teams (event_id, captain_id, name, name_key) VALUES (?, ?, ?, ?)
			ON CONFLICT(event_id, captain_id) DO UPDATE SET name=excluded.name, name_key=excluded.name_key
			RETURNING id`, event, captain, name, key).Scan(&id)
	})
	return id, err
}

func (s *Store) WithdrawTeam(ctx context.Context, event int64, captain string, now time.Time) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM teams WHERE event_id=? AND captain_id=? AND EXISTS
		(SELECT 1 FROM events WHERE id=? AND starts_at>? AND cancelled=0)`, event, captain, event, now.Unix())
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return ErrTeam
	}
	return err
}

func (s *Store) RecordScore(ctx context.Context, event, team int64, score int, now time.Time) error {
	if score < 0 || score > 1_000_000 {
		return ErrScore
	}
	r, err := s.db.ExecContext(ctx, `UPDATE teams SET score=? WHERE id=? AND event_id=? AND EXISTS
		(SELECT 1 FROM events WHERE id=? AND starts_at<=? AND cancelled=0)`, score, team, event, event, now.Unix())
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return ErrScore
	}
	return err
}

func (s *Store) Leaderboard(ctx context.Context, event int64, page int) ([]Team, error) {
	if page < 1 || page > 500 {
		return nil, errors.New("page must be between 1 and 500")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.name, t.score, rank() OVER (ORDER BY t.score DESC)
		FROM teams t JOIN events e ON e.id=t.event_id WHERE e.id=? AND e.cancelled=0
		ORDER BY t.score DESC, t.id LIMIT 10 OFFSET ?`, event, (page-1)*10)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []Team
	for rows.Next() {
		var team Team
		if err := rows.Scan(&team.ID, &team.Name, &team.Score, &team.Rank); err != nil {
			return nil, err
		}
		results = append(results, team)
	}
	return results, rows.Err()
}
