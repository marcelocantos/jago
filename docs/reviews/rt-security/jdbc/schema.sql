CREATE TABLE sec_users (
    uname VARCHAR(64) PRIMARY KEY,
    pwd   VARCHAR(256) NOT NULL,
    active BOOLEAN NOT NULL
);

CREATE TABLE sec_auths (
    uname VARCHAR(64) NOT NULL,
    auth  VARCHAR(64) NOT NULL
);
