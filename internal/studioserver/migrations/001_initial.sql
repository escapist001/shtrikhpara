CREATE TABLE IF NOT EXISTS studio_projects (
    id text PRIMARY KEY,
    snapshot jsonb NOT NULL
);

CREATE TABLE IF NOT EXISTS studio_blobs (
    digest text PRIMARY KEY CHECK (digest ~ '^[0-9a-f]{64}$'),
    payload bytea NOT NULL
);
