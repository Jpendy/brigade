-- The self-test fixture for TestSchemaConventions (ADR-0002 §3, §4): each id or *_cents column
-- below breaks a rule once, except fixture.ok's, which follow them all. Loaded after the migrations.
CREATE SCHEMA fixture;

CREATE TABLE fixture.ok (
    id          uuid   PRIMARY KEY DEFAULT uuidv7(),
    price_cents bigint NOT NULL CHECK (price_cents >= 0)
);

-- §3: a bigint identity, and a uuid with the wrong default.
CREATE TABLE fixture.bigint_ids (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY);
CREATE TABLE fixture.random_ids (id uuid PRIMARY KEY DEFAULT gen_random_uuid());

-- §4: the wrong type, no check, a check that isn't >= 0, and a right check that is NOT ENFORCED
-- or NOT VALID, which reads the same as text but guarantees nothing about the rows.
CREATE TABLE fixture.money (
    int_cents         integer NOT NULL CHECK (int_cents >= 0),
    unchecked_cents   bigint  NOT NULL,
    positive_cents    bigint  NOT NULL CHECK (positive_cents > 0),
    unenforced_cents  bigint  NOT NULL CHECK (unenforced_cents >= 0) NOT ENFORCED,
    unvalidated_cents bigint  NOT NULL
);
-- NOT VALID exists only on ALTER TABLE.
ALTER TABLE fixture.money ADD CONSTRAINT unvalidated_cents_check CHECK (unvalidated_cents >= 0) NOT VALID;
