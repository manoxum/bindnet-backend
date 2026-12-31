-- Areas que ja vivem aqui (as outras continuam no PostgreSQL).
CREATE TABLE embedded_areas (
	name        TEXT PRIMARY KEY,
	imported_at TIMESTAMP NOT NULL
);
