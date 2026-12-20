CREATE TABLE site_daily (
    site_id bigint NOT NULL REFERENCES sites,
    day date NOT NULL,
    pv bigint NOT NULL,
    uv bigint NOT NULL,
    PRIMARY KEY (site_id, day)
);

-- The single writer assigns page IDs in memory, including while offline.
CREATE TABLE pages (
    id bigint PRIMARY KEY CHECK (id > 0),
    site_id bigint NOT NULL REFERENCES sites,
    path text NOT NULL,
    pv bigint NOT NULL DEFAULT 0,
    uv bigint NOT NULL DEFAULT 0
);
CREATE INDEX pages_by_site ON pages (site_id);

CREATE TABLE page_daily (
    page_id bigint NOT NULL REFERENCES pages,
    day date NOT NULL,
    pv bigint NOT NULL,
    uv bigint NOT NULL,
    PRIMARY KEY (page_id, day)
);

-- Every site visitor also visited at least one page.
CREATE TABLE page_visitors (
    day date NOT NULL,
    page_id bigint NOT NULL REFERENCES pages,
    ip inet NOT NULL,
    PRIMARY KEY (day, page_id, ip)
);

-- Only one batch can be in flight. Keep just its last successful receipt.
CREATE TABLE statistics_checkpoint (
    singleton boolean PRIMARY KEY CHECK (singleton),
    batch text NOT NULL
);
INSERT INTO statistics_checkpoint VALUES (true, '');
