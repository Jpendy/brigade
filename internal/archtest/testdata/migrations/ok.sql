-- Both timeouts first, in either order, with comments and odd spacing around them: not flagged.
SET   LOCAL statement_timeout = '30s';
set local lock_timeout = '5s';

CREATE TABLE things (id uuid PRIMARY KEY);
