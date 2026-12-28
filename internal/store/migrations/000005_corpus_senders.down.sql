ALTER TABLE chase_oauth_states
  DROP CONSTRAINT IF EXISTS chase_oauth_states_kind_check;

ALTER TABLE chase_oauth_states
  ADD CONSTRAINT chase_oauth_states_kind_check
  CHECK (kind IN ('oidc', 'gmail'));

DROP TABLE IF EXISTS chase_corpus_sends;

DELETE FROM chase_gmail_connections WHERE mailbox_role <> 'receiver';

ALTER TABLE chase_gmail_connections
  DROP CONSTRAINT IF EXISTS chase_gmail_connections_pkey;

ALTER TABLE chase_gmail_connections
  ADD PRIMARY KEY (tenant_id);

ALTER TABLE chase_gmail_connections
  DROP COLUMN IF EXISTS mailbox_role;
