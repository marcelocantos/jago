-- The schema every rt/jdbc and rt/tx scenario runs against. Applied
-- once per database by the harness (rt/jdbc/jdbctest); seed.sql resets
-- the rows before each scenario.
CREATE TABLE account (
    id       integer PRIMARY KEY,
    owner    varchar(50) NOT NULL,
    balance  numeric(12,2) NOT NULL,
    active   boolean NOT NULL DEFAULT true,
    note     text,
    CONSTRAINT balance_nonneg CHECK (balance >= 0),
    CONSTRAINT owner_unique UNIQUE (owner)
);

CREATE TABLE entry (
    id          bigserial PRIMARY KEY,
    account_id  integer NOT NULL REFERENCES account(id),
    amount      numeric(12,2) NOT NULL,
    memo        varchar(20),
    created_at  timestamp NOT NULL DEFAULT '2024-01-01 00:00:00'
);

-- A constraint checked only at commit, for commit-failure scenarios.
CREATE TABLE deferred_ref (
    id          integer PRIMARY KEY,
    account_id  integer NOT NULL,
    CONSTRAINT deferred_fk FOREIGN KEY (account_id) REFERENCES account(id)
        DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE typed (
    id         integer PRIMARY KEY,
    c_bool     boolean,
    c_int2     smallint,
    c_int4     integer,
    c_int8     bigint,
    c_float4   real,
    c_float8   double precision,
    c_numeric  numeric(20,6),
    c_text     text,
    c_varchar  varchar(40),
    c_char     char(5),
    c_date     date,
    c_time     time,
    c_ts       timestamp,
    c_tstz     timestamptz,
    c_uuid     uuid,
    c_bytea    bytea,
    c_jsonb    jsonb,
    c_ints     integer[]
);

CREATE TABLE audit (
    id    serial PRIMARY KEY,
    what  text NOT NULL
);

-- A PostgreSQL enum and an array column: types the driver has no Java
-- class for.
CREATE TYPE mood AS ENUM ('happy', 'sad', 'calm');

CREATE TABLE person (
    id    integer PRIMARY KEY,
    name  text NOT NULL,
    mood  mood,
    tags  text[]
);
