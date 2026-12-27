CREATE TABLE sessions (
    id              INTEGER PRIMARY KEY,
    started_at      INTEGER NOT NULL,
    ended_at        INTEGER,
    planned_seconds INTEGER NOT NULL CHECK (planned_seconds > 0),
    elapsed_seconds INTEGER NOT NULL DEFAULT 0 CHECK (elapsed_seconds >= 0),
    status          TEXT    NOT NULL CHECK (status IN ('running', 'completed', 'stopped', 'interrupted')),
    adapter         TEXT    NOT NULL CHECK (json_valid(adapter)),
    isp             TEXT    NOT NULL DEFAULT '',
    per_app         INTEGER NOT NULL DEFAULT 0 CHECK (per_app IN (0, 1)),
    score           INTEGER NOT NULL DEFAULT 0 CHECK (score BETWEEN 0 AND 100),
    grade           TEXT    NOT NULL DEFAULT '',
    incident_count  INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX idx_sessions_started ON sessions (started_at DESC);
CREATE UNIQUE INDEX idx_sessions_single_running ON sessions (status) WHERE status = 'running';

CREATE TABLE targets (
    id         INTEGER PRIMARY KEY,
    session_id INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK (kind IN ('gateway', 'isp', 'internet')),
    address    TEXT    NOT NULL,
    label      TEXT    NOT NULL,
    UNIQUE (session_id, address)
) STRICT;

CREATE TABLE ping_samples (
    target_id INTEGER NOT NULL REFERENCES targets (id) ON DELETE CASCADE,
    second    INTEGER NOT NULL CHECK (second >= 0),
    rtt_us    INTEGER,
    PRIMARY KEY (target_id, second)
) STRICT, WITHOUT ROWID;

CREATE TABLE link_samples (
    session_id INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    second     INTEGER NOT NULL CHECK (second >= 0),
    down_bps   INTEGER NOT NULL,
    up_bps     INTEGER NOT NULL,
    signal_pct INTEGER NOT NULL DEFAULT 0,
    testing    INTEGER NOT NULL DEFAULT 0 CHECK (testing IN (0, 1)),
    PRIMARY KEY (session_id, second)
) STRICT, WITHOUT ROWID;

CREATE TABLE dns_samples (
    session_id INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    second     INTEGER NOT NULL CHECK (second >= 0),
    elapsed_us INTEGER,
    PRIMARY KEY (session_id, second)
) STRICT, WITHOUT ROWID;

CREATE TABLE apps (
    id        INTEGER PRIMARY KEY,
    key       TEXT NOT NULL UNIQUE,
    name      TEXT NOT NULL,
    publisher TEXT NOT NULL DEFAULT '',
    path      TEXT NOT NULL DEFAULT '',
    kind      TEXT NOT NULL CHECK (kind IN ('program', 'system'))
) STRICT;

CREATE TABLE traffic_samples (
    session_id  INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    app_id      INTEGER NOT NULL REFERENCES apps (id),
    slot        INTEGER NOT NULL CHECK (slot >= 0),
    down_bytes  INTEGER NOT NULL DEFAULT 0,
    up_bytes    INTEGER NOT NULL DEFAULT 0,
    local_bytes INTEGER NOT NULL DEFAULT 0,
    retransmits INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (session_id, app_id, slot)
) STRICT, WITHOUT ROWID;

CREATE INDEX idx_traffic_app ON traffic_samples (app_id);

CREATE TABLE speed_tests (
    id             INTEGER PRIMARY KEY,
    session_id     INTEGER REFERENCES sessions (id) ON DELETE CASCADE,
    second         INTEGER NOT NULL DEFAULT 0,
    started_at     INTEGER NOT NULL,
    provider       TEXT    NOT NULL,
    server         TEXT    NOT NULL DEFAULT '',
    location       TEXT    NOT NULL DEFAULT '',
    isp            TEXT    NOT NULL DEFAULT '',
    connection     TEXT    NOT NULL DEFAULT '',
    mode           TEXT    NOT NULL DEFAULT 'multi' CHECK (mode IN ('multi', 'single')),
    ping_ms        REAL    NOT NULL DEFAULT 0,
    jitter_ms      REAL    NOT NULL DEFAULT 0,
    loss_pct       REAL    NOT NULL DEFAULT 0 CHECK (loss_pct BETWEEN 0 AND 100),
    down_mbps      REAL    NOT NULL DEFAULT 0,
    up_mbps        REAL    NOT NULL DEFAULT 0,
    loaded_down_ms REAL    NOT NULL DEFAULT 0,
    loaded_up_ms   REAL    NOT NULL DEFAULT 0,
    bytes_used     INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX idx_speed_started ON speed_tests (started_at DESC);
CREATE INDEX idx_speed_session ON speed_tests (session_id) WHERE session_id IS NOT NULL;

CREATE TABLE incidents (
    id             INTEGER PRIMARY KEY,
    session_id     INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    kind           TEXT    NOT NULL CHECK (kind IN ('outage', 'loss', 'latency', 'jitter', 'dns', 'local')),
    origin         TEXT    NOT NULL CHECK (origin IN ('local', 'congestion', 'isp', 'route', 'dns', 'unknown')),
    severity       INTEGER NOT NULL CHECK (severity BETWEEN 1 AND 3),
    from_second    INTEGER NOT NULL,
    to_second      INTEGER NOT NULL,
    peak_ms        REAL    NOT NULL DEFAULT 0,
    loss_pct       REAL    NOT NULL DEFAULT 0,
    link_usage_pct REAL    NOT NULL DEFAULT 0,
    app_id         INTEGER REFERENCES apps (id),
    CHECK (to_second >= from_second)
) STRICT;

CREATE INDEX idx_incidents_session ON incidents (session_id, from_second);

CREATE TABLE remedy_runs (
    id          INTEGER PRIMARY KEY,
    remedy_id   TEXT    NOT NULL,
    session_id  INTEGER REFERENCES sessions (id) ON DELETE SET NULL,
    started_at  INTEGER NOT NULL,
    finished_at INTEGER,
    outcome     TEXT    NOT NULL CHECK (outcome IN ('running', 'done', 'failed', 'restart')),
    message     TEXT    NOT NULL DEFAULT '',
    before_ms   REAL    NOT NULL DEFAULT 0,
    after_ms    REAL    NOT NULL DEFAULT 0,
    before_loss REAL    NOT NULL DEFAULT 0,
    after_loss  REAL    NOT NULL DEFAULT 0,
    undo_data   TEXT    NOT NULL DEFAULT '',
    undone_at   INTEGER
) STRICT;

CREATE INDEX idx_remedy_started ON remedy_runs (started_at DESC);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT, WITHOUT ROWID;
