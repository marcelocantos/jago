BEGIN ISOLATION LEVEL READ COMMITTED;
INSERT INTO accounts (login, secret, active, locked, expired, stale) VALUES
    ('cataloguer', '{noop}fixture', true, false, false, false),
    ('visitor', '{noop}fixture', true, false, false, false),
    ('former', '{noop}fixture', false, false, false, false),
    ('onleave', '{noop}fixture', true, true, false, false);
INSERT INTO teams (id, name, authority) VALUES (7, 'catalogue', 'CATALOGUE');
INSERT INTO team_members (login, team_id) VALUES ('cataloguer', 7), ('former', 7), ('onleave', 7);
INSERT INTO direct_grants (login, authority) VALUES ('visitor', 'BROWSE');
COMMIT;
