package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"sismo/internal/analysis"
	"sismo/internal/model"
)

type Batch struct {
	Pings   []model.PingSample
	Links   []model.LinkSample
	DNS     []model.DNSSample
	Traffic []model.TrafficSample
	Elapsed int
}

const sessionColumns = `id, started_at, ended_at, planned_seconds, elapsed_seconds, status, adapter, isp, per_app, score, grade, incident_count`

type scanner interface{ Scan(...any) error }

func scanSession(row scanner) (model.Session, error) {
	var (
		s       model.Session
		started sql.NullInt64
		ended   sql.NullInt64
		adapter string
	)
	err := row.Scan(&s.ID, &started, &ended, &s.PlannedSeconds, &s.ElapsedSeconds, &s.Status, &adapter, &s.ISP, &s.PerApp, &s.Score, &s.Grade, &s.Incidents)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	s.StartedAt, s.EndedAt = fromMillis(started), fromMillis(ended)
	return s, json.Unmarshal([]byte(adapter), &s.Adapter)
}

func (s *Store) CreateSession(ctx context.Context, session model.Session, targets []model.Target) (model.Session, []model.Target, error) {
	adapter, err := json.Marshal(session.Adapter)
	if err != nil {
		return session, nil, err
	}
	saved := make([]model.Target, len(targets))
	err = s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO sessions (started_at, planned_seconds, status, adapter, isp, per_app) VALUES (?, ?, ?, ?, ?, ?)`,
			session.StartedAt.UnixMilli(), session.PlannedSeconds, string(session.Status), string(adapter), session.ISP, session.PerApp)
		if err != nil {
			return fmt.Errorf("criar diagnóstico: %w", err)
		}
		if session.ID, err = result.LastInsertId(); err != nil {
			return err
		}
		for i, t := range targets {
			result, err := tx.ExecContext(ctx, `INSERT INTO targets (session_id, kind, address, label) VALUES (?, ?, ?, ?)`, session.ID, string(t.Kind), t.Address, t.Label)
			if err != nil {
				return fmt.Errorf("criar alvo: %w", err)
			}
			saved[i] = t
			if saved[i].ID, err = result.LastInsertId(); err != nil {
				return err
			}
		}
		return nil
	})
	return session, saved, err
}

func (s *Store) Append(ctx context.Context, sessionID int64, b Batch) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		insert := func(query string, count int, args func(int) []any) error {
			if count == 0 {
				return nil
			}
			stmt, err := tx.PrepareContext(ctx, query)
			if err != nil {
				return err
			}
			defer stmt.Close()
			for i := range count {
				if _, err := stmt.ExecContext(ctx, args(i)...); err != nil {
					return err
				}
			}
			return nil
		}
		return errors.Join(
			insert(`INSERT OR REPLACE INTO ping_samples (target_id, second, rtt_us) VALUES (?, ?, ?)`, len(b.Pings), func(i int) []any {
				p := b.Pings[i]
				return []any{p.TargetID, p.Second, micros(p.RTT, p.Lost)}
			}),
			insert(`INSERT OR REPLACE INTO link_samples (session_id, second, down_bps, up_bps, signal_pct, testing) VALUES (?, ?, ?, ?, ?, ?)`, len(b.Links), func(i int) []any {
				l := b.Links[i]
				return []any{sessionID, l.Second, int64(l.Down), int64(l.Up), l.Signal, l.Testing}
			}),
			insert(`INSERT OR REPLACE INTO dns_samples (session_id, second, elapsed_us) VALUES (?, ?, ?)`, len(b.DNS), func(i int) []any {
				d := b.DNS[i]
				return []any{sessionID, d.Second, micros(d.MS, d.Failed)}
			}),
			insert(`INSERT INTO traffic_samples (session_id, app_id, slot, down_bytes, up_bytes, local_bytes, retransmits) VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (session_id, app_id, slot) DO UPDATE SET down_bytes = down_bytes + excluded.down_bytes, up_bytes = up_bytes + excluded.up_bytes,
				local_bytes = local_bytes + excluded.local_bytes, retransmits = retransmits + excluded.retransmits`, len(b.Traffic), func(i int) []any {
				t := b.Traffic[i]
				return []any{sessionID, t.AppID, t.Slot, t.Down, t.Up, t.Local, t.Retransmits}
			}),
			insert(`UPDATE sessions SET elapsed_seconds = MAX(elapsed_seconds, ?) WHERE id = ?`, 1, func(int) []any { return []any{b.Elapsed, sessionID} }),
		)
	})
}

func micros(ms float64, missing bool) any {
	if missing || math.IsNaN(ms) {
		return nil
	}
	return int64(math.Round(ms * 1000))
}

func (s *Store) UpdateISP(ctx context.Context, sessionID int64, isp string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET isp = ? WHERE id = ?`, isp, sessionID)
	return err
}

func (s *Store) FinishSession(ctx context.Context, r analysis.Report, status model.SessionStatus, endedAt time.Time) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM incidents WHERE session_id = ?`, r.Session.ID); err != nil {
			return err
		}
		for _, i := range r.Incidents {
			_, err := tx.ExecContext(ctx, `INSERT INTO incidents (session_id, kind, origin, severity, from_second, to_second, peak_ms, loss_pct, link_usage_pct, app_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				r.Session.ID, string(i.Kind), string(i.Origin), i.Severity, i.From, i.To, i.PeakMS, i.LossPct, i.LinkUsagePct, nullID(i.AppID))
			if err != nil {
				return fmt.Errorf("gravar instabilidade: %w", err)
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE sessions SET status = ?, ended_at = ?, elapsed_seconds = ?, per_app = ?, score = ?, grade = ?, incident_count = ? WHERE id = ?`,
			string(status), endedAt.UnixMilli(), r.Seconds, r.Session.PerApp, r.Score, r.Grade, len(r.Incidents), r.Session.ID)
		return err
	})
}

func (s *Store) RunningSessions(ctx context.Context) ([]model.Session, error) {
	return s.sessions(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE status = 'running'`)
}

func (s *Store) Sessions(ctx context.Context, limit, offset int) ([]model.Session, error) {
	return s.sessions(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE status <> 'running' ORDER BY started_at DESC LIMIT ? OFFSET ?`, limit, offset)
}

func (s *Store) sessions(ctx context.Context, query string, args ...any) ([]model.Session, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Session{}
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSession(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND status <> 'running'`, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

func (s *Store) Load(ctx context.Context, id int64) (analysis.Input, error) {
	var in analysis.Input
	session, err := scanSession(s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ?`, id))
	if err != nil {
		return in, err
	}
	in.Session = session
	loaders := []func(context.Context, int64, *analysis.Input) error{s.loadPings, s.loadLinks, s.loadDNS, s.loadTraffic, s.loadSpeed}
	for _, load := range loaders {
		if err := load(ctx, id, &in); err != nil {
			return in, fmt.Errorf("carregar diagnóstico %d: %w", id, err)
		}
	}
	return in, nil
}

func (s *Store) each(ctx context.Context, query string, id int64, read func(scanner) error) error {
	rows, err := s.db.QueryContext(ctx, query, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) loadPings(ctx context.Context, id int64, in *analysis.Input) error {
	index := map[int64]int{}
	err := s.each(ctx, `SELECT id, kind, address, label FROM targets WHERE session_id = ? ORDER BY id`, id, func(row scanner) error {
		var t model.Target
		if err := row.Scan(&t.ID, &t.Kind, &t.Address, &t.Label); err != nil {
			return err
		}
		index[t.ID] = len(in.Targets)
		in.Targets = append(in.Targets, analysis.TargetSeries{Target: t})
		return nil
	})
	if err != nil {
		return err
	}
	return s.each(ctx, `SELECT p.target_id, p.second, p.rtt_us FROM ping_samples p JOIN targets t ON t.id = p.target_id WHERE t.session_id = ? ORDER BY p.target_id, p.second`, id, func(row scanner) error {
		var p model.PingSample
		var rtt sql.NullInt64
		if err := row.Scan(&p.TargetID, &p.Second, &rtt); err != nil {
			return err
		}
		p.RTT, p.Lost = float64(rtt.Int64)/1000, !rtt.Valid
		series := &in.Targets[index[p.TargetID]]
		series.Samples = append(series.Samples, p)
		return nil
	})
}

func (s *Store) loadLinks(ctx context.Context, id int64, in *analysis.Input) error {
	return s.each(ctx, `SELECT second, down_bps, up_bps, signal_pct, testing FROM link_samples WHERE session_id = ? ORDER BY second`, id, func(row scanner) error {
		var l model.LinkSample
		if err := row.Scan(&l.Second, &l.Down, &l.Up, &l.Signal, &l.Testing); err != nil {
			return err
		}
		in.Link = append(in.Link, l)
		return nil
	})
}

func (s *Store) loadDNS(ctx context.Context, id int64, in *analysis.Input) error {
	return s.each(ctx, `SELECT second, elapsed_us FROM dns_samples WHERE session_id = ? ORDER BY second`, id, func(row scanner) error {
		var d model.DNSSample
		var elapsed sql.NullInt64
		if err := row.Scan(&d.Second, &elapsed); err != nil {
			return err
		}
		d.MS, d.Failed = float64(elapsed.Int64)/1000, !elapsed.Valid
		in.DNS = append(in.DNS, d)
		return nil
	})
}

func (s *Store) loadTraffic(ctx context.Context, id int64, in *analysis.Input) error {
	index := map[int64]int{}
	return s.each(ctx, `SELECT a.id, a.key, a.name, a.publisher, a.path, a.kind, t.slot, t.down_bytes, t.up_bytes, t.local_bytes, t.retransmits
		FROM traffic_samples t JOIN apps a ON a.id = t.app_id WHERE t.session_id = ? ORDER BY a.id, t.slot`, id, func(row scanner) error {
		var a model.App
		var t model.TrafficSample
		if err := row.Scan(&a.ID, &a.Key, &a.Name, &a.Publisher, &a.Path, &a.Kind, &t.Slot, &t.Down, &t.Up, &t.Local, &t.Retransmits); err != nil {
			return err
		}
		t.AppID = a.ID
		i, ok := index[a.ID]
		if !ok {
			i = len(in.Apps)
			index[a.ID] = i
			in.Apps = append(in.Apps, analysis.AppSeries{App: a})
		}
		in.Apps[i].Samples = append(in.Apps[i].Samples, t)
		return nil
	})
}

func (s *Store) loadSpeed(ctx context.Context, id int64, in *analysis.Input) error {
	return s.each(ctx, `SELECT `+speedColumns+` FROM speed_tests WHERE session_id = ? ORDER BY started_at`, id, func(row scanner) error {
		t, err := scanSpeed(row)
		in.SpeedTests = append(in.SpeedTests, t)
		return err
	})
}

func (s *Store) EnsureApp(ctx context.Context, a model.App) (model.App, error) {
	err := s.db.QueryRowContext(ctx, `INSERT INTO apps (key, name, publisher, path, kind) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET name = excluded.name, publisher = excluded.publisher, path = excluded.path, kind = excluded.kind RETURNING id`,
		a.Key, a.Name, a.Publisher, a.Path, string(a.Kind)).Scan(&a.ID)
	return a, err
}
