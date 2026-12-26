-- Optionale Anmeldung über einen OIDC-Anbieter. Zugeordnet wird nur über Issuer und sub, nie über die E-Mail.
CREATE TABLE oidc_identity (
    issuer     TEXT NOT NULL,
    subject    TEXT NOT NULL,
    user_id    TEXT NOT NULL REFERENCES user (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (issuer, subject),
    UNIQUE (issuer, user_id)
) STRICT;
CREATE INDEX oidc_identity_user ON oidc_identity (user_id);

-- Verschlüsseltes ID-Token, nur für die Abmeldung beim Anbieter.
ALTER TABLE session ADD COLUMN id_token BLOB;
