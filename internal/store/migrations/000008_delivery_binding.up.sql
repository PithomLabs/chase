-- E1 (EmailDelivery): RFC Message-ID is a typed identity distinct from
-- provider thread IDs. Approval rows persist the threading headers
-- approved at creation; actions and ingested messages carry their own
-- RFC Message-ID columns.

ALTER TABLE chase_approvals ADD COLUMN in_reply_to TEXT NOT NULL DEFAULT '';
ALTER TABLE chase_approvals ADD COLUMN "references" TEXT NOT NULL DEFAULT '';

ALTER TABLE chase_external_actions ADD COLUMN rfc822_message_id TEXT NOT NULL DEFAULT '';

ALTER TABLE chase_gmail_messages ADD COLUMN rfc822_message_id TEXT NOT NULL DEFAULT '';
