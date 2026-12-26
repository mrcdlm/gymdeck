-- Benutzer und Anmeldung. Tokens und Codes liegen nur als SHA-256 in der Datenbank.
CREATE TABLE user (
    id             TEXT PRIMARY KEY,
    name           TEXT NOT NULL UNIQUE COLLATE NOCASE,
    is_admin       INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    password_hash  TEXT NOT NULL,
    totp_secret    BLOB,             -- verschlüsselt, NULL = kein zweiter Faktor
    totp_pending   BLOB,             -- verschlüsselt, wartet auf den ersten richtigen Code
    totp_last_step INTEGER NOT NULL DEFAULT 0, -- jeder Code gilt nur einmal
    created_at     TEXT NOT NULL
) STRICT;

CREATE TABLE recovery_code (
    user_id   TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    code_hash BLOB NOT NULL,
    PRIMARY KEY (user_id, code_hash)
) STRICT, WITHOUT ROWID;

CREATE TABLE session (
    id           TEXT PRIMARY KEY,   -- zum Anzeigen und Beenden, kein Geheimnis
    token_hash   BLOB NOT NULL UNIQUE,
    user_id      TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    user_agent   TEXT NOT NULL,
    ip           TEXT NOT NULL
) STRICT;
CREATE INDEX session_user ON session (user_id);

CREATE TABLE invite (
    token_hash BLOB PRIMARY KEY,
    created_by TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL
) STRICT;
CREATE INDEX invite_creator ON invite (created_by);
