const root = document.getElementById('root');
const conn = document.getElementById('connection');
let csrfToken = '';
const blockedFallbacks = {
  gmail_expired: 'Gmail authorization expired — reconnect the mailbox.',
  box_unverifiable: 'Box document unverifiable — source/version cross-check failed.',
  pinecone_no_candidate: 'No matching evidence found — Owner review required.',
  governing_sow_ambiguous: 'Governing SOW ambiguous — no response can be authorized.',
  governing_evidence_missing: 'No governing agreement found — no response can be authorized.',
  approval_payload_changed: 'Approved message changed — previous approval is invalid.',
  gmail_outcome_unknown: 'Gmail send outcome UNKNOWN — do not retry automatically.',
  gmail_no_correspondence: 'No Gmail correspondence found for this case — connect Gmail or sync the mailbox.',
  gmail_decision_pending: 'Gmail sending is disabled — Owner must choose Option A (real send) or Option B (no-send demo).',
  gmail_not_applied: 'Gmail did not accept the message — nothing was sent. Start a new review to prepare a fresh approval.',
  evidence_check_unavailable: 'Supporting document check could not complete — try again.',
  client_correspondence_unmatched: 'No correspondence from the authorized client sender — owner review required.',
  agent_empty_draft: 'Generated response was empty — start a new review.',
  agent_inference_failed: 'Generated response could not be prepared — owner review required.'
};
const stepLabels = {
  'gmail.retrieving': 'Reading client email',
  'correspondence.preflight': 'Checking client correspondence',
  'evidence.searching': 'Searching supporting documents',
  'evidence.verifying': 'Verifying supporting evidence',
  'proposal.drafting': 'Preparing response for approval',
  'gmail.send': 'Sending approved response'
};
const statusLabels = {
  'running': 'in progress',
  'completed': 'done',
  'failed': 'will retry',
  'blocked': 'needs attention'
};
function setHeaderForSession(signedIn) {
  ['connect-gmail', 'sync-gmail', 'logout'].forEach(id => {
    const node = document.getElementById(id);
    if (node) node.style.display = signedIn ? '' : 'none';
  });
}
function esc(s) { return String(s ?? ''); }
function el(tag, cls, text) { const n = document.createElement(tag); if (cls) n.className = cls; if (text !== undefined) n.textContent = esc(text); return n; }
function money(minor, cur) { return `${cur || 'USD'} ${(Number(minor || 0) / 100).toFixed(2)}`; }
function newRequestID() {
  if (window.crypto && window.crypto.randomUUID) return window.crypto.randomUUID();
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`;
}
async function post(path, body) {
  const res = await fetch(path, { method: 'POST', headers: {'Content-Type':'application/json', 'X-Chase-CSRF': csrfToken}, body: JSON.stringify(body || {}) });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}
function invoiceCard(d) {
  const c = el('div');
  const h = el('div', 'row');
  const left = el('div');
  const collection = d.invoice.collection_state === 'paused' ? 'Paused' : 'Disputed';
  const payment = d.invoice.payment_state === 'paid' ? 'Paid' : 'Unpaid';
  left.appendChild(el('h2', '', d.client ? d.client.name : 'Client'));
  left.appendChild(el('div', '', `${d.invoice.number} · ${money(d.invoice.amount_minor, d.invoice.currency)} · due ${String(d.invoice.due_date || '').slice(0,10)} · ${d.client ? d.client.contact_email : ''}`));
  left.appendChild(el('div', 'muted', `Case status: ${collection} · Invoice: ${payment}`));
  h.appendChild(left);
  h.appendChild(el('span', 'badge' + (d.invoice.collection_state === 'paused' ? ' blocked' : ''), collection));
  c.appendChild(h);
  return c;
}
function corpusCard(d) {
  const card = el('div');
  card.appendChild(el('h3', '', 'Demo corpus delivery'));
  const c = d.corpus || {};
  card.appendChild(el('div', '', `Recipient mailbox: ${c.recipient || ''}`));
  const roleLabels = {client: 'Client sender', distractor: 'Distractor sender', ap: 'Accounting (AP) sender'};
  (c.senders || []).forEach(s => {
    const row = el('div', '', '');
    const label = `${roleLabels[s.role] || s.role}: ${s.email ? s.email + ' (' + s.status + ')' : s.status}`;
    row.appendChild(el('span', '', label));
    if (s.status !== 'connected') {
      const a = el('a', 'button-link', 'Connect');
      a.href = '/gmail/sender/connect?role=' + encodeURIComponent(s.role);
      row.appendChild(a);
    } else {
      const disc = el('button', 'secondary', 'Disconnect');
      disc.onclick = async () => { disc.disabled = true; try { await post('/gmail/sender/disconnect', {role: s.role}); await refresh(); } catch (e) { showError(e); disc.disabled = false; } };
      row.appendChild(disc);
    }
    card.appendChild(row);
  });
  const manifest = el('div', 'muted', '');
  manifest.appendChild(el('div', '', 'Exact manifest (packet order):'));
  (c.manifest || []).forEach(m => {
    manifest.appendChild(el('div', '', `#${m.seq} ${m.sender_role} · ${m.thread_group} · ${m.subject}`));
  });
  card.appendChild(manifest);
  const statusText = c.delivery_status === 'complete'
    ? `Delivered ${c.applied}/${c.total} (generation ${c.generation})`
    : c.generation ? `Delivery ${c.delivery_status}: ${c.applied}/${c.total} (generation ${c.generation})` : 'Not sent yet';
  card.appendChild(el('div', '', statusText));
  const actions = el('div', 'actions');
  let label = 'Send 14-message demo corpus';
  let payload = {};
  if (c.delivery_status === 'complete') { label = 'Send corpus again (new delivery)'; payload = {new_delivery: true}; }
  else if (c.generation) { label = `Resume corpus send (${c.applied}/${c.total})`; }
  const btn = el('button', 'primary', label);
  btn.disabled = !c.ready;
  if (!c.ready) card.appendChild(el('p', 'muted', 'Connect all three sender accounts first. Each connect is a Google consent for that controlled account.'));
  btn.onclick = async () => {
    const warn = payload.new_delivery
      ? `Send another full 14-message corpus delivery to ${c.recipient}? The previous delivery remains in the mailbox history.`
      : `Send the exact 14-message demo corpus to ${c.recipient}? Each message is sent from its connected sender account.`;
    if (!confirm(warn)) return;
    btn.disabled = true;
    try { await post('/api/corpus/send', payload); await refresh(); } catch (e) { showError(e); btn.disabled = false; }
  };
  actions.appendChild(btn);
  card.appendChild(actions);
  return card;
}
function eventsCard(d) {
  const c = el('div');
  c.appendChild(el('h3', '', 'Progress'));
  const ul = el('ul', 'steps');
  const seen = new Set();
  (d.events || []).forEach(ev => {
    if (ev.status === 'running' && seen.has(ev.step)) return;
    seen.add(ev.step);
    const li = el('li');
    const left = el('div');
    left.appendChild(el('span', '', stepLabels[ev.step] || 'Updating case'));
    if (ev.detail) left.appendChild(el('div', 'muted step-detail', ev.detail));
    li.appendChild(left);
    li.appendChild(el('span', 'pill ' + ev.status, statusLabels[ev.status] || ev.status));
    ul.appendChild(li);
  });
  if (!ul.children.length) ul.appendChild(el('li', 'muted', 'Waiting to begin the review…'));
  c.appendChild(ul);
  return c;
}
function unboundCard(d) {
  if (!d.unbound_threads || !d.unbound_threads.length) return null;
  const c = el('div', 'card');
  c.appendChild(el('h3', '', 'Messages not linked to this case'));
  c.appendChild(el('p', 'muted', 'These email threads stay separate from the case until you confirm they belong to this invoice.'));
  d.unbound_threads.slice(0, 5).forEach(t => {
    const row = el('div', 'row evidence');
    const left = el('div');
    left.appendChild(el('div', '', `${t.subject || '(no subject)'} — ${t.from || ''}`));
    left.appendChild(el('div', 'muted', `${t.message_count} message${t.message_count === 1 ? '' : 's'}${t.snippet ? ' · ' + t.snippet : ''}`));
    const btn = el('button', 'secondary', `Link to ${d.invoice.number}`);
    btn.onclick = async () => {
      btn.disabled = true;
      try { await post('/api/gmail/bind-thread', {thread_id: t.thread_id, invoice_id: d.invoice.id}); await refresh(); }
      catch (e) { showError(e); btn.disabled = false; }
    };
    row.append(left, btn);
    c.appendChild(row);
  });
  return c;
}
function render(d) {
  setHeaderForSession(true);
  const gmail = d.gmail_connection?.status || 'disconnected';
  conn.textContent = `Workspace: ${d.tenant?.name || ''} · Gmail: ${gmail === 'connected' ? 'connected' : gmail}`;
  root.innerHTML = '';
  root.appendChild(invoiceCard(d));
  const unbound = unboundCard(d);
  if (unbound) root.appendChild(unbound);
  if (d.ui_state === 'ready') {
    root.appendChild(el('h3', '', 'Ready'));
    if (gmail !== 'connected') {
      root.appendChild(el('p', 'warning', 'Connect the Owner mailbox to let CHASE retrieve the client correspondence automatically.'));
    }
    root.appendChild(corpusCard(d));
    root.appendChild(el('p', 'muted', 'Start CHASE to review the dispute and prepare an evidence-backed response for your approval.'));
    const actions = el('div', 'actions');
    const btn = el('button', 'primary', 'Start review');
    btn.onclick = async () => { btn.disabled = true; try { await post('/api/run-agent', {invoice_id: d.invoice.id, request_id: newRequestID()}); await refresh(); } catch (e) { showError(e); btn.disabled = false; } };
    actions.appendChild(btn);
    root.appendChild(actions);
    return;
  }
  if (d.ui_state === 'running') {
    root.appendChild(el('h3', '', 'Working on your case'));
    root.appendChild(el('p', 'muted', 'CHASE is reviewing the client email and verifying the supporting documents. Progress below reflects recorded case activity.'));
    root.appendChild(eventsCard(d));
    setTimeout(refresh, 1000);
    return;
  }
  if (d.ui_state === 'needs_approval') {
    root.appendChild(el('h3', '', 'Needs your approval'));
    if (d.proposal && (d.proposal.explanation || d.proposal.limitations)) {
      const summary = el('div', 'card');
      summary.appendChild(el('h3', '', 'What CHASE found and recommends'));
      if (d.proposal.explanation) summary.appendChild(el('div', '', d.proposal.explanation));
      if (d.proposal.limitations) summary.appendChild(el('div', 'muted', d.proposal.limitations));
      root.appendChild(summary);
    }
    if (d.dispute_messages && d.dispute_messages.length) {
      const ev = el('div');
      ev.appendChild(el('h3', '', 'Client correspondence'));
      d.dispute_messages.slice(0,5).forEach(m => {
        const block = el('div', 'evidence');
        block.appendChild(el('div', '', `${m.subject} — ${m.from}`));
        block.appendChild(el('div', 'muted', m.snippet || ''));
        ev.appendChild(block);
      });
      root.appendChild(ev);
    }
    if (d.proposal && d.proposal.evidence_refs) {
      const ev = el('div');
      ev.appendChild(el('h3', '', 'Supporting documents verified from Box'));
      d.proposal.evidence_refs.forEach(ref => {
        const block = el('div', 'evidence');
        block.appendChild(el('div', '', `Document ${ref.document_id || ref.box_file_id} · page ${ref.page}${ref.section ? ' · ' + ref.section : ''}`));
        block.appendChild(el('div', 'muted', ref.passage));
        ev.appendChild(block);
      });
      root.appendChild(ev);
    }
    const approval = d.approval || {};
    const card = el('div');
    card.appendChild(el('h3', '', 'Message awaiting approval'));
    card.appendChild(el('div', '', `To: ${approval.recipient || ''}`));
    card.appendChild(el('div', '', `From: ${d.delivery_from || ''}`));
    card.appendChild(el('div', '', `Via: ${d.delivery_provider || ''}${d.delivery_mode ? ' · ' + d.delivery_mode : ''}`));
    card.appendChild(el('div', '', `Subject: ${approval.subject || ''}`));
    const msg = el('pre', 'msg', d.proposal ? d.proposal.body : '');
    card.appendChild(msg);
    const warn = el('div', 'approval-warning', 'You are approving this exact recipient and message. Any change requires new approval.');
    card.appendChild(warn);
    const digest = el('div', '', 'Approval digest: ');
    digest.appendChild(el('span', 'digest', String(approval.payload_digest || '').slice(0,8)));
    digest.appendChild(el('span', 'muted', ` (expires ${approval.expires_at || ''})`));
    card.appendChild(digest);
    const actions = el('div', 'actions');
    const approve = el('button', 'primary', 'Approve & Send');
    approve.onclick = async () => { approve.disabled = true; try { await post('/api/approve', {invoice_id: d.invoice.id, approval_id: approval.id, payload_digest: approval.payload_digest, decision: 'approve'}); await refresh(); } catch (e) { showError(e); approve.disabled = false; } };
    const reject = el('button', 'secondary', 'Reject');
    reject.onclick = async () => { reject.disabled = true; try { await post('/api/reject', {invoice_id: d.invoice.id, approval_id: approval.id, payload_digest: approval.payload_digest, decision: 'reject'}); await refresh(); } catch (e) { showError(e); reject.disabled = false; } };
    const escBtn = el('button', 'danger', 'Escalate');
    escBtn.onclick = async () => {
      const reason = prompt('Reason for pausing this case (required):');
      if (!reason || !reason.trim()) return;
      escBtn.disabled = true;
      try { await post('/api/escalate', {invoice_id: d.invoice.id, reason: reason.trim()}); await refresh(); } catch (e) { showError(e); escBtn.disabled = false; }
    };
    actions.append(approve, reject, escBtn);
    card.appendChild(actions);
    root.appendChild(card);
    return;
  }
  if (d.ui_state === 'completed') {
    root.appendChild(el('h3', '', 'Completed'));
    const c = el('div');
    c.appendChild(el('div', '', `Email receipt: ${d.action?.provider_ref || ''}`));
    if (d.action?.provider) c.appendChild(el('div', '', `Provider: ${d.action.provider}`));
    if (d.action?.thread_id) c.appendChild(el('div', '', `Thread: ${d.action.thread_id}`));
    if (d.action?.rfc822_message_id) c.appendChild(el('div', '', `Message-ID: ${d.action.rfc822_message_id}`));
    c.appendChild(el('div', 'muted', `Recorded: ${d.action?.updated_at || ''}`));
    root.appendChild(c);
    root.appendChild(el('p', 'muted', 'The page reflects the latest saved case state. Refresh to reload it.'));
    const rerun = el('div', 'actions');
    const btn = el('button', 'primary', 'Start review');
    btn.onclick = async () => { btn.disabled = true; try { await post('/api/run-agent', {invoice_id: d.invoice.id, request_id: newRequestID()}); await refresh(); } catch (e) { showError(e); btn.disabled = false; } };
    rerun.appendChild(btn);
    root.appendChild(rerun);
    return;
  }
  // Blocked
  root.appendChild(el('h3', '', 'Needs attention'));
  const reason = d.blocked_reason || 'unknown';
  const msg = d.blocked_message || blockedFallbacks[reason] || 'Owner review required.';
  const banner = el('div', 'card');
  banner.style.borderColor = '#fecdca';
  banner.appendChild(el('strong', '', msg));
  if (reason === 'paused' && d.invoice?.pause_reason) banner.appendChild(el('div', '', `Pause reason: ${d.invoice.pause_reason}`));
  if (reason === 'gmail_expired' || reason === 'gmail_no_correspondence') {
    const a = el('a', 'button-link', 'Reconnect Gmail');
    a.href = '/gmail/connect';
    banner.appendChild(a);
  }
  root.appendChild(banner);
  if (reason !== 'paused' && reason !== 'gmail_outcome_unknown') {
    const actions = el('div', 'actions');
    const btn = el('button', 'primary', 'Start review');
    btn.onclick = async () => { btn.disabled = true; try { await post('/api/run-agent', {invoice_id: d.invoice.id, request_id: newRequestID()}); await refresh(); } catch (e) { showError(e); btn.disabled = false; } };
    actions.appendChild(btn);
    root.appendChild(actions);
  }
  if (d.events && d.events.length) root.appendChild(eventsCard(d));
  return;
}
function showError(e) { root.prepend(el('div', 'error', e && e.message ? e.message : String(e))); }
async function refresh() {
  try {
    const res = await fetch('/api/dashboard');
    if (res.status === 401) {
      setHeaderForSession(false);
      conn.textContent = '';
      root.innerHTML = '';
      root.appendChild(el('h3', '', 'Welcome to CHASE'));
      root.appendChild(el('p', '', 'Sign in with the authorized Owner Google account to review your client dispute and approve a response.'));
      const a = el('a', 'button-link', 'Sign in with Google');
      a.href = '/auth/google/login';
      root.appendChild(a);
      return;
    }
    if (res.status === 403) {
      setHeaderForSession(false);
      conn.textContent = '';
      root.innerHTML = '';
      root.appendChild(el('h3', '', 'Access needed'));
      root.appendChild(el('p', '', 'That Google account is not authorized for this CHASE workspace. Sign in with the Owner account or ask the workspace Owner for access.'));
      const a = el('a', 'button-link', 'Sign in with a different account');
      a.href = '/auth/google/login';
      root.appendChild(a);
      return;
    }
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    csrfToken = data.csrf_token || '';
    render(data);
  } catch (e) { showError(e); }
}
refresh();

async function syncGmail() {
  const syncGmailBtn = document.getElementById('sync-gmail');
  if (syncGmailBtn) syncGmailBtn.disabled = true;
  try { await post('/api/gmail/sync', {sync_id: newRequestID()}); await refresh(); }
  catch (e) { showError(e); }
  finally { if (syncGmailBtn) syncGmailBtn.disabled = false; }
}
const syncGmailBtn = document.getElementById('sync-gmail');
if (syncGmailBtn) syncGmailBtn.onclick = syncGmail;

const logoutBtn = document.getElementById('logout');
if (logoutBtn) logoutBtn.onclick = async () => {
  await fetch('/auth/logout', {method: 'POST', headers: {'X-Chase-CSRF': csrfToken}});
  location.reload();
};
