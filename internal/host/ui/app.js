const root = document.getElementById('root');
const conn = document.getElementById('connection');
let csrfToken = '';
const blockedFallbacks = {
  gmail_expired: 'Gmail authorization expired — reconnect the mailbox.',
  box_unverifiable: 'Box document unverifiable — source/version cross-check failed.',
  pinecone_no_candidate: 'No matching evidence found — Owner review required.',
  governing_sow_ambiguous: 'Governing SOW ambiguous — no response can be authorized.',
  approval_payload_changed: 'Approved message changed — previous approval is invalid.',
  gmail_outcome_unknown: 'Gmail send outcome UNKNOWN — do not retry automatically.'
};
function esc(s) { return String(s ?? ''); }
function el(tag, cls, text) { const n = document.createElement(tag); if (cls) n.className = cls; if (text !== undefined) n.textContent = esc(text); return n; }
function money(minor, cur) { return `${cur || 'USD'} ${(Number(minor || 0) / 100).toFixed(2)}`; }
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
  left.appendChild(el('h2', '', d.client ? d.client.name : 'Client'));
  left.appendChild(el('div', '', `${d.invoice.number} · ${money(d.invoice.amount_minor, d.invoice.currency)} · due ${String(d.invoice.due_date || '').slice(0,10)} · ${d.client ? d.client.contact_email : ''}`));
  left.appendChild(el('div', 'muted', `Collection state: ${d.invoice.collection_state} · Payment state: ${d.invoice.payment_state}`));
  h.appendChild(left);
  h.appendChild(el('span', 'badge' + (d.invoice.collection_state === 'paused' ? ' blocked' : ''), d.invoice.collection_state));
  c.appendChild(h);
  return c;
}
function eventsCard(d) {
  const c = el('div');
  c.appendChild(el('h3', '', 'Execution steps (actual events)'));
  const ul = el('ul', 'steps');
  const seen = new Set();
  (d.events || []).forEach(ev => {
    if (ev.status === 'running' && seen.has(ev.step)) return;
    seen.add(ev.step);
    const li = el('li');
    li.appendChild(el('span', '', ev.step + (ev.detail ? ` — ${ev.detail}` : '')));
    li.appendChild(el('span', 'pill ' + ev.status, ev.status));
    ul.appendChild(li);
  });
  if (!ul.children.length) ul.appendChild(el('li', 'muted', 'Waiting for Role 2a to start…'));
  c.appendChild(ul);
  return c;
}
function render(d) {
  conn.textContent = `Tenant: ${d.tenant?.name || ''} · Gmail: ${d.gmail_connection?.status || 'disconnected'}`;
  root.innerHTML = '';
  root.appendChild(invoiceCard(d));
  if (d.ui_state === 'ready') {
    root.appendChild(el('h3', '', 'Ready'));
    root.appendChild(el('p', 'muted', 'No active run. Start the Personal Agent to review the dispute and prepare an evidence-backed response.'));
    const actions = el('div', 'actions');
    const btn = el('button', 'primary', 'Run agent');
    btn.onclick = async () => { btn.disabled = true; try { await post('/api/run-agent', {invoice_id: d.invoice.id}); await refresh(); } catch (e) { showError(e); btn.disabled = false; } };
    actions.appendChild(btn);
    root.appendChild(actions);
    return;
  }
  if (d.ui_state === 'running') {
    root.appendChild(el('h3', '', 'Running'));
    root.appendChild(el('p', 'muted', 'CHASE is working through the retry-safe durable path. Progress below reflects only events emitted by Core.'));
    root.appendChild(eventsCard(d));
    setTimeout(refresh, 1000);
    return;
  }
  if (d.ui_state === 'needs_approval') {
    root.appendChild(el('h3', '', 'Needs approval'));
    if (d.dispute_messages && d.dispute_messages.length) {
      const ev = el('div');
      ev.appendChild(el('h3', '', 'Retrieved Gmail correspondence'));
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
      ev.appendChild(el('h3', '', 'Verified Box evidence'));
      d.proposal.evidence_refs.forEach(ref => {
        const block = el('div', 'evidence');
        block.appendChild(el('div', '', `Box file ${ref.box_file_id} · version ${ref.box_version_id} · page ${ref.page}${ref.section ? ' · ' + ref.section : ''}`));
        block.appendChild(el('div', 'muted', ref.passage));
        ev.appendChild(block);
      });
      root.appendChild(ev);
    }
    const approval = d.approval || {};
    const card = el('div');
    card.appendChild(el('h3', '', 'Proposed response'));
    card.appendChild(el('div', '', `TO: ${approval.recipient || ''}`));
    card.appendChild(el('div', '', `SUBJECT: ${approval.subject || ''}`));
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
    c.appendChild(el('div', '', `Gmail receipt: ${d.action?.provider_ref || ''}`));
    c.appendChild(el('div', '', `Thread: ${d.action?.thread_id || ''}`));
    c.appendChild(el('div', 'muted', `Recorded: ${d.action?.updated_at || ''}`));
    root.appendChild(c);
    root.appendChild(el('p', 'muted', 'Post the stale request state? This page reflects Core state on refresh.'));
    return;
  }
  // Blocked
  root.appendChild(el('h3', '', 'Blocked'));
  const reason = d.blocked_reason || 'unknown';
  const msg = d.blocked_message || blockedFallbacks[reason] || 'Owner review required.';
  const banner = el('div', 'card');
  banner.style.borderColor = '#fecdca';
  banner.appendChild(el('strong', '', msg));
  banner.appendChild(el('div', 'muted', `Reason code: ${reason}`));
  if (reason === 'paused' && d.invoice?.pause_reason) banner.appendChild(el('div', '', `Pause reason: ${d.invoice.pause_reason}`));
  root.appendChild(banner);
  if (d.events && d.events.length) root.appendChild(eventsCard(d));
  return;
}
function showError(e) { root.appendChild(el('div', 'error', e && e.message ? e.message : String(e))); }
async function refresh() {
  try {
    const res = await fetch('/api/dashboard');
    if (res.status === 401) {
      root.innerHTML = '';
      root.appendChild(el('p', '', 'Please sign in to CHASE.'));
      const a = el('a', '', 'Sign in with Google');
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

const logoutBtn = document.getElementById('logout');
if (logoutBtn) logoutBtn.onclick = async () => {
  await fetch('/auth/logout', {method: 'POST', headers: {'X-Chase-CSRF': csrfToken}});
  location.reload();
};
