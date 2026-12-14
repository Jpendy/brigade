-- Sets lock_timeout, but statement_timeout only after a CREATE: flagged for statement_timeout.
SET LOCAL lock_timeout = '5s';

CREATE TABLE things (id uuid PRIMARY KEY);

SET LOCAL statement_timeout = '30s';
