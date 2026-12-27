-- Ausdauer und Körpergewicht, unabhängig von der Quelle: von Hand, Import, später Apple Health und Garmin.
-- deleted bleibt stehen, damit eine Quelle Gelöschtes nicht wieder anlegt.
CREATE TABLE cardio (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    type       TEXT NOT NULL, -- siehe internal/training/cardio.go
    local_date TEXT NOT NULL,
    started_at TEXT,
    duration_s INTEGER CHECK (duration_s > 0),
    distance_m INTEGER CHECK (distance_m > 0),
    avg_hr     INTEGER,
    max_hr     INTEGER,
    note       TEXT NOT NULL DEFAULT '',
    source     TEXT NOT NULL DEFAULT 'manual',
    source_id  TEXT,
    deleted    INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1)),
    created_at TEXT NOT NULL,
    CHECK (duration_s IS NOT NULL OR distance_m IS NOT NULL),
    UNIQUE (user_id, source, source_id)
) STRICT;
CREATE INDEX cardio_user_date ON cardio (user_id, local_date);

-- Ein Wert pro Tag und Quelle. Der Tag ist der Schlüssel, deshalb braucht es keine ID.
CREATE TABLE body_weight (
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    local_date TEXT NOT NULL,
    source     TEXT NOT NULL,
    weight_g   INTEGER NOT NULL CHECK (weight_g > 0),
    deleted    INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1)),
    PRIMARY KEY (user_id, local_date, source)
) STRICT, WITHOUT ROWID;
