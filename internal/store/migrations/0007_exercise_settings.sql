-- Einstellungen einer Übung, z. B. Sitzhöhe oder Griff: Liste aus frei gewähltem Namen und Wert als JSON.
-- Sie werden immer zusammen gelesen und geschrieben, deshalb keine eigene Tabelle.
ALTER TABLE exercise ADD COLUMN settings TEXT NOT NULL DEFAULT '[]';
