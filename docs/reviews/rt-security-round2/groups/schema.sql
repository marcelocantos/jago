BEGIN ISOLATION LEVEL READ COMMITTED;
CREATE TABLE accounts (
    login text PRIMARY KEY,
    secret text NOT NULL,
    active boolean NOT NULL,
    locked boolean NOT NULL,
    expired boolean NOT NULL,
    stale boolean NOT NULL
);
CREATE TABLE direct_grants (
    login text NOT NULL REFERENCES accounts,
    authority text NOT NULL,
    PRIMARY KEY (login, authority)
);
CREATE TABLE teams (
    id integer PRIMARY KEY,
    name text NOT NULL UNIQUE,
    authority text NOT NULL
);
CREATE TABLE team_members (
    login text NOT NULL REFERENCES accounts,
    team_id integer NOT NULL REFERENCES teams,
    PRIMARY KEY (login, team_id)
);
COMMIT;
