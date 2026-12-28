-- Aufgezeichnete Strecke einer Einheit draußen. Eigene Tabelle, denn die meisten Einheiten haben keine.
-- lines ist eine JSON-Liste, je Abschnitt ohne Unterbrechung ein Text im Format „Encoded Polyline“ mit fünf Nachkommastellen.
CREATE TABLE cardio_route (
    cardio_id TEXT PRIMARY KEY REFERENCES cardio (id) ON DELETE CASCADE,
    user_id   TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    lines     TEXT NOT NULL
) STRICT;
CREATE INDEX cardio_route_user ON cardio_route (user_id);
