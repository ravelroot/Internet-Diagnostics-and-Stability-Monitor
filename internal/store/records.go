package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sismo/internal/model"
)

const speedColumns = `id, session_id, second, started_at, provider, server, location, isp, connection, mode, ping_ms, jitter_ms, loss_pct, down_mbps, up_mbps, loaded_down_ms, loaded_up_ms, bytes_used`

func scanSpeed(row scanner) (model.SpeedTest, error) {
	var t model.SpeedTest
	var session, started sql.NullInt64
	err := row.Scan(&t.ID, &session, &t.Second, &started, &t.Provider, &t.Server, &t.Location, &t.ISP, &t.Connection, &t.Mode,
		&t.PingMS, &t.JitterMS, &t.LossPct, &t.DownMbps, &t.UpMbps, &t.LoadedDownMS, &t.LoadedUpMS, &t.BytesUsed)
	t.SessionID, t.StartedAt = session.Int64, fromMillis(started)
	return t, err
}

func (s *Store) SaveSpeedTest(ctx context.Context, t model.SpeedTest) (model.SpeedTest, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO speed_tests (session_id, second, started_at, provider, server, location, isp, connection, mode, ping_ms, jitter_ms, loss_pct, down_mbps, up_mbps, loaded_down_ms, loaded_up_ms, bytes_used)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullID(t.SessionID), t.Second, t.StartedAt.UnixMilli(), t.Provider, t.Server, t.Location, t.ISP, t.Connection, t.Mode,
		t.PingMS, t.JitterMS, t.LossPct, t.DownMbps, t.UpMbps, t.LoadedDownMS, t.LoadedUpMS, t.BytesUsed)
	if err != nil {
		return t, err
	}
	t.ID, err = result.LastInsertId()
	return t, err
}

func (s *Store) SpeedTests(ctx context.Context, limit, offset int) ([]model.SpeedTest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+speedColumns+` FROM speed_tests ORDER BY started_at DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SpeedTest{}
	for rows.Next() {
		t, err := scanSpeed(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSpeedTest(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM speed_tests WHERE id = ? AND session_id IS NULL`, id)
	return err
}

func (s *Store) StartRemedy(ctx context.Context, r model.RemedyRun) (model.RemedyRun, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO remedy_runs (remedy_id, session_id, started_at, outcome, before_ms, before_loss) VALUES (?, ?, ?, 'running', ?, ?)`,
		r.RemedyID, nullID(r.SessionID), r.StartedAt.UnixMilli(), r.BeforeMS, r.BeforeLoss)
	if err != nil {
		return r, err
	}
	r.ID, err = result.LastInsertId()
	return r, err
}

func (s *Store) FinishRemedy(ctx context.Context, r model.RemedyRun) error {
	_, err := s.db.ExecContext(ctx, `UPDATE remedy_runs SET finished_at = ?, outcome = ?, message = ?, after_ms = ?, after_loss = ?, undo_data = ? WHERE id = ?`,
		r.FinishedAt.UnixMilli(), r.Outcome, r.Message, r.AfterMS, r.AfterLoss, r.UndoData, r.ID)
	return err
}

func (s *Store) MarkUndone(ctx context.Context, id int64, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE remedy_runs SET undone_at = ? WHERE id = ?`, at.UnixMilli(), id)
	return err
}

const remedyColumns = `id, remedy_id, session_id, started_at, finished_at, outcome, message, before_ms, after_ms, before_loss, after_loss, undo_data, undone_at`

func scanRemedy(row scanner) (model.RemedyRun, error) {
	var r model.RemedyRun
	var session, started, finished, undone sql.NullInt64
	err := row.Scan(&r.ID, &r.RemedyID, &session, &started, &finished, &r.Outcome, &r.Message, &r.BeforeMS, &r.AfterMS, &r.BeforeLoss, &r.AfterLoss, &r.UndoData, &undone)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	r.SessionID, r.StartedAt, r.FinishedAt, r.UndoneAt = session.Int64, fromMillis(started), fromMillis(finished), fromMillis(undone)
	r.Undoable = r.UndoData != "" && !undone.Valid && r.Outcome == "done"
	return r, err
}

func (s *Store) Remedy(ctx context.Context, id int64) (model.RemedyRun, error) {
	return scanRemedy(s.db.QueryRowContext(ctx, `SELECT `+remedyColumns+` FROM remedy_runs WHERE id = ?`, id))
}

func (s *Store) Remedies(ctx context.Context, limit int) ([]model.RemedyRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+remedyColumns+` FROM remedy_runs ORDER BY started_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RemedyRun{}
	for rows.Next() {
		r, err := scanRemedy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const settingsKey = "app"

func (s *Store) Settings(ctx context.Context) (model.Settings, error) {
	settings := model.DefaultSettings()
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	return settings, json.Unmarshal([]byte(raw), &settings)
}

func (s *Store) SaveSettings(ctx context.Context, settings model.Settings) error {
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, settingsKey, string(raw))
	return err
}

func (s *Store) Purge(ctx context.Context, before time.Time) (int64, error) {
	var removed int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		for _, query := range []string{
			`DELETE FROM sessions WHERE started_at < ? AND status <> 'running'`,
			`DELETE FROM speed_tests WHERE started_at < ? AND session_id IS NULL`,
			`DELETE FROM remedy_runs WHERE started_at < ? AND (undo_data = '' OR undone_at IS NOT NULL)`,
		} {
			result, err := tx.ExecContext(ctx, query, before.UnixMilli())
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			removed += n
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE id NOT IN (SELECT app_id FROM traffic_samples) AND id NOT IN (SELECT app_id FROM incidents WHERE app_id IS NOT NULL)`)
		return err
	})
	return removed, err
}

func (s *Store) DeleteAll(ctx context.Context) error {
	err := s.write(ctx, func(tx *sql.Tx) error {
		for _, query := range []string{
			`DELETE FROM sessions WHERE status <> 'running'`,
			`DELETE FROM speed_tests WHERE session_id IS NULL`,
			`DELETE FROM remedy_runs WHERE undo_data = '' OR undone_at IS NOT NULL`,
			`DELETE FROM apps WHERE id NOT IN (SELECT app_id FROM traffic_samples)`,
		} {
			if _, err := tx.ExecContext(ctx, query); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `VACUUM`)
	return err
}
