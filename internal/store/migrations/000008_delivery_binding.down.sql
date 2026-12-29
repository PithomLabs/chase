ALTER TABLE chase_gmail_messages DROP COLUMN IF EXISTS rfc822_message_id;
ALTER TABLE chase_external_actions DROP COLUMN IF EXISTS rfc822_message_id;
ALTER TABLE chase_approvals DROP COLUMN IF EXISTS "references";
ALTER TABLE chase_approvals DROP COLUMN IF EXISTS in_reply_to;
