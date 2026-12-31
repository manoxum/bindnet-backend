-- Mesmas colunas, tipos e valores por omissao que no PostgreSQL.
CREATE TABLE snx_settings (
	id         INTEGER PRIMARY KEY DEFAULT 1,
	host       BOOLEAN NOT NULL DEFAULT FALSE CHECK (host IN (0, 1)),
	updated_at TIMESTAMP NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%f+00:00', 'now'))
);
CREATE TABLE snx_access (
	mac        TEXT PRIMARY KEY NOT NULL,
	created_at TIMESTAMP NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%f+00:00', 'now'))
);
