-- Übungen, Programme und Trainings. IDs sind UUIDs und entstehen auf dem Gerät.
-- Gewichte in Gramm. "value" sind Wiederholungen, bei Übungen auf Zeit Sekunden.
CREATE TABLE exercise (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    name       TEXT NOT NULL COLLATE NOCASE,
    kind       TEXT NOT NULL CHECK (kind IN ('weight', 'bodyweight', 'time')),
    step_g     INTEGER NOT NULL CHECK (step_g >= 0),
    archived   INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE (user_id, name)
) STRICT;

CREATE TABLE exercise_muscle (
    exercise_id TEXT NOT NULL REFERENCES exercise (id) ON DELETE CASCADE,
    muscle      TEXT NOT NULL,
    PRIMARY KEY (exercise_id, muscle)
) STRICT, WITHOUT ROWID;

CREATE TABLE program (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    schedule   TEXT NOT NULL CHECK (schedule IN ('rotation', 'weekdays', 'free')),
    active     INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX program_user ON program (user_id);
CREATE UNIQUE INDEX program_active ON program (user_id) WHERE active = 1;

CREATE TABLE program_day (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    program_id TEXT NOT NULL REFERENCES program (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    position   INTEGER NOT NULL,
    weekday    INTEGER NOT NULL DEFAULT 0 CHECK (weekday BETWEEN 0 AND 7) -- 1 = Montag, 0 = keiner
) STRICT;
CREATE INDEX program_day_program ON program_day (program_id);

CREATE TABLE program_exercise (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    day_id      TEXT NOT NULL REFERENCES program_day (id) ON DELETE CASCADE,
    exercise_id TEXT NOT NULL REFERENCES exercise (id),
    position    INTEGER NOT NULL,
    sets        INTEGER NOT NULL,
    min_value   INTEGER NOT NULL,
    max_value   INTEGER NOT NULL,
    rest_s      INTEGER NOT NULL,
    superset    INTEGER NOT NULL DEFAULT 0, -- gleiche Zahl = gleicher Supersatz, 0 = keiner
    note        TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX program_exercise_day ON program_exercise (day_id);
CREATE INDEX program_exercise_exercise ON program_exercise (exercise_id);

-- changed_at ist die Änderungszeit auf dem Gerät in Millisekunden: Beim Abgleich gewinnt die letzte Änderung.
CREATE TABLE workout (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    day_id     TEXT REFERENCES program_day (id) ON DELETE SET NULL,
    day_name   TEXT NOT NULL, -- Name von damals
    local_date TEXT NOT NULL,
    started_at TEXT,
    ended_at   TEXT,
    note       TEXT NOT NULL DEFAULT '',
    source     TEXT NOT NULL DEFAULT 'manual',
    source_id  TEXT,
    deleted    INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1)),
    changed_at INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (user_id, source, source_id)
) STRICT;
CREATE INDEX workout_user_date ON workout (user_id, local_date);
CREATE INDEX workout_day ON workout (day_id);

-- Die Vorgaben von damals stehen hier. Spätere Änderungen am Plan ändern alte Trainings nicht.
CREATE TABLE workout_exercise (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    workout_id  TEXT NOT NULL REFERENCES workout (id) ON DELETE CASCADE,
    exercise_id TEXT NOT NULL REFERENCES exercise (id),
    position    INTEGER NOT NULL,
    sets        INTEGER NOT NULL,
    min_value   INTEGER NOT NULL,
    max_value   INTEGER NOT NULL,
    rest_s      INTEGER NOT NULL,
    superset    INTEGER NOT NULL DEFAULT 0,
    note        TEXT NOT NULL DEFAULT '',
    removed     INTEGER NOT NULL DEFAULT 0 CHECK (removed IN (0, 1)),
    changed_at  INTEGER NOT NULL
) STRICT;
CREATE INDEX workout_exercise_workout ON workout_exercise (workout_id);
CREATE INDEX workout_exercise_exercise ON workout_exercise (exercise_id);

CREATE TABLE workout_set (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    workout_exercise_id TEXT NOT NULL REFERENCES workout_exercise (id) ON DELETE CASCADE,
    position            INTEGER NOT NULL,
    weight_g            INTEGER NOT NULL CHECK (weight_g >= 0),
    value               INTEGER NOT NULL CHECK (value >= 0),
    warmup              INTEGER NOT NULL DEFAULT 0 CHECK (warmup IN (0, 1)),
    deleted             INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1)),
    changed_at          INTEGER NOT NULL
) STRICT;
CREATE INDEX workout_set_exercise ON workout_set (workout_exercise_id);
