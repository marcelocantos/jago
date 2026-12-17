CREATE TABLE tickets (id integer PRIMARY KEY, project varchar, effort bigint, open boolean);
CREATE TABLE tags (id integer PRIMARY KEY, label varchar);
CREATE TABLE labels (ticket_id integer REFERENCES tickets, tag_id integer REFERENCES tags,
                     PRIMARY KEY (ticket_id, tag_id));
INSERT INTO tickets VALUES (501,'R&D',6000000000,true),(707,'R&D',-1,false),(808,'empty',null,null);
INSERT INTO tags VALUES (1,'blue'),(2,'green');
INSERT INTO labels VALUES (501,1),(501,2),(707,1);
