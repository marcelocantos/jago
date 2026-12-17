CREATE TABLE releases (catalog_no INTEGER PRIMARY KEY, category TEXT, caption TEXT);
CREATE TABLE performers (artist_no INTEGER PRIMARY KEY, stage_name TEXT);
CREATE TABLE credits (
    release_id INTEGER REFERENCES releases,
    performer_id INTEGER REFERENCES performers,
    PRIMARY KEY (release_id, performer_id)
);
INSERT INTO releases (catalog_no, category, caption)
VALUES (7, 'jazz', 'Arch & <Rock>'), (23, 'folk', 'Sea'), (1, 'jazz', 'Blue'), (47, NULL, 'Cloud');
INSERT INTO performers (artist_no, stage_name) VALUES (61, 'Jo'), (12, 'Yan');
INSERT INTO credits (release_id, performer_id) VALUES (7, 61), (7, 12), (1, 12);
