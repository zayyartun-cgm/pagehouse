-- +goose Up
CREATE TABLE novels (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    url        TEXT NOT NULL UNIQUE,
    source     TEXT NOT NULL,
    title      TEXT NOT NULL,
    author     TEXT,
    cover_url  TEXT,
    synopsis   TEXT,
    language   TEXT NOT NULL DEFAULT 'en',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX novels_source_idx ON novels (source);

CREATE TABLE chapters (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    novel_id     BIGINT NOT NULL REFERENCES novels (id) ON DELETE CASCADE,
    idx          INT NOT NULL,          -- 1-based reading order
    title        TEXT NOT NULL,
    url          TEXT NOT NULL,
    content_html TEXT,                  -- NULL until downloaded
    fetched_at   TIMESTAMPTZ,
    UNIQUE (novel_id, idx)
);

CREATE TABLE jobs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind        TEXT NOT NULL,          -- crawl | epub
    status      TEXT NOT NULL DEFAULT 'queued',
    url         TEXT,
    novel_id    BIGINT REFERENCES novels (id) ON DELETE SET NULL,
    options     JSONB NOT NULL DEFAULT '{}',
    progress    INT NOT NULL DEFAULT 0,
    total       INT NOT NULL DEFAULT 0,
    message     TEXT,
    error       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);
CREATE INDEX jobs_status_idx ON jobs (status);
CREATE INDEX jobs_created_at_idx ON jobs (created_at DESC);

-- +goose Down
DROP TABLE jobs;
DROP TABLE chapters;
DROP TABLE novels;
