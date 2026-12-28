
Sign-in works — that's the seeded INV-001 case live in your dashboard. Before you connect Gmail, let me verify the backend prerequisites read-only: membership subject binding from your login, Gmail OAuth config presence, and sender configuration.

Ran 3 commands · ctrl+o

Confirmed from the database side: your login bound the membership (ask@pithomlabs.com, owner, Google subject now linked), one live session exists, and the seeded case is in place (1 invoice, 4 documents, Gmail not yet connected). Everything backend-side is ready for the corpus phase.

Your next steps in the UI at https://chase-core.fly.dev/:

1. Connect Gmail — click Connect Gmail and approve the Google consent for the receiver mailbox. The callback is https://chase-core.fly.dev/gmail/callback; if Google returns a redirect_uri_mismatch error, add that exact URI under the ...1frbervi client in Google Cloud Console first, then retry.
2. Send the 14 corpus messages from the three controlled accounts to ask@pithomlabs.com, in the packet's order, using Gmail compose/reply for threading (details in demo-corpus-delivery.md:3). The configured client sender is the one listed address; distractor/AP accounts stay unlisted so their threads remain excluded.
3. Sync Gmail once all messages are sent, and wait for it to finish.
4. Don't click Start review yet — tell me "corpus sent + synced" and I'll verify from the database that Threads 1 and 4 bound to INV-001 while Threads 2 and 3 stayed excluded. After that, you'll start the review yourself during the recording (draft generation is the Start review button), and we stop at draft approval with nothing sent.



