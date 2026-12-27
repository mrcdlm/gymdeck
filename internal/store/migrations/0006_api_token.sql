-- Schlüssel für Datenquellen. Sie dürfen nur Daten anliefern und liegen nur als SHA-256 in der Datenbank.
CREATE TABLE api_token (
    id           TEXT PRIMARY KEY,
    token_hash   BLOB NOT NULL UNIQUE,
    user_id      TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    source       TEXT NOT NULL, -- Herkunft der gelieferten Einträge, z. B. apple_health
    created_at   TEXT NOT NULL,
    last_used_at TEXT
) STRICT;
CREATE INDEX api_token_user ON api_token (user_id);
