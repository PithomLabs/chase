// Prompt25 definitive demo capture: genuine LOCAL Start review ->
// prepared approval, five caption scenes, plus BENCHMARK appendix.
// Demo-only tooling. The Start review click is performed by the
// human operator in the headed window (script pauses and waits);
// no API shortcut, no state fabrication, no retries. Never clicks
// Approve & Send (none exists), Reject, or Escalate.
import { chromium } from 'playwright-core';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const BASE = process.env.DEMO_BASE_URL;
const OUT = path.resolve(process.env.DEMO_OUT_DIR || 'demo-artifacts-final');
const VIDEO_DIR = path.join(OUT, 'video');
const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));
const CHROME = process.env.CHROME_PATH ||
  path.join(os.homedir(), '.cache/ms-playwright/chromium-1259/chrome-linux64/chrome');
const FFMPEG = process.env.FFMPEG_PATH ||
  path.join(os.homedir(), '.cache/ms-playwright/ffmpeg-1013/ffmpeg-linux');
const VIEW = { width: 1920, height: 1080 };
const CLICK_WAIT_MS = 300_000;
const COMMIT = process.env.DEMO_COMMIT_SHA || '(unknown)';
const TREE = process.env.DEMO_TREE_SHA || '(unknown)';
const LATENCY_MS = Number(process.env.DEMO_PROVIDER_LATENCY_MS || 0);
const EXPECTED_BOX_IDS = (process.env.DEMO_EXPECTED_BOX_IDS || '').split(',').filter(Boolean);
const APPENDIX = process.argv.includes('--appendix');

fs.mkdirSync(VIDEO_DIR, { recursive: true });
const events = [];
const t0 = Date.now();
const log = (scene, msg, extra = {}) => {
  const e = { t: new Date().toISOString(), elapsed_s: +((Date.now() - t0) / 1000).toFixed(1), scene, msg, ...extra };
  events.push(e);
  console.log(JSON.stringify(e));
  try { fs.appendFileSync(path.join(OUT, 'capture-live.log'), JSON.stringify(e) + '\n'); } catch {}
};
const fail = (msg) => { log('ASSERT', `FAIL: ${msg}`); fs.writeFileSync(path.join(OUT, 'capture.log.json'), JSON.stringify({ commit: COMMIT, tree: TREE, provider_latency_ms: LATENCY_MS, events }, null, 2)); process.exit(3); };
log('ENV', 'capture environment', { commit: COMMIT, tree: TREE, provider_latency_ms: LATENCY_MS, latency_note: 'test-only demoLatency hook in golden harness; pads provider-double response timing only — no workflow state, ordering, or outcome effect', provenance: 'LOCAL' });
const assert = (cond, msg) => { if (!cond) fail(msg); log('ASSERT', `PASS: ${msg}`); };

async function caption(page, text) {
  await page.evaluate((t) => {
    let bar = document.getElementById('demo-caption');
    if (!bar) {
      bar = document.createElement('div');
      bar.id = 'demo-caption';
      bar.style.cssText = 'pointer-events:none;position:fixed;left:50%;transform:translateX(-50%);bottom:18px;z-index:2147483646;max-width:1180px;background:rgba(10,16,28,.92);color:#fff;font:600 21px/1.45 system-ui,sans-serif;text-align:center;padding:12px 22px;border-radius:10px;';
      document.body.appendChild(bar);
    }
    bar.textContent = t;
  }, text);
}

async function panel(page, html) {
  await page.evaluate((h) => {
    let p = document.getElementById('demo-supplemental');
    if (!p) {
      p = document.createElement('div');
      p.id = 'demo-supplemental';
      p.style.cssText = 'pointer-events:none;position:fixed;top:18px;right:18px;z-index:2147483646;width:430px;background:rgba(255,255,255,.97);color:#0f172a;font:15px/1.5 system-ui,sans-serif;padding:14px 18px;border-radius:10px;box-shadow:0 8px 30px rgba(0,0,0,.35);white-space:pre-wrap;';
      document.body.appendChild(p);
    }
    p.innerHTML = h;
    p.style.display = h ? 'block' : 'none';
  }, html);
}

const browser = await chromium.launch({
  executablePath: CHROME,
  headless: process.env.CAPTURE_HEADLESS === '1',
});

if (APPENDIX) {
  // BENCHMARK appendix: title + inv900 ground-truth panel (values
  // supplied by the Go driver from the scenario files + real test
  // result). Separate video file; primary ends on prepared artifact.
  const context = await browser.newContext({ viewport: VIEW, deviceScaleFactor: 1, recordVideo: { dir: VIDEO_DIR, size: VIEW } });
  const page = await context.newPage();
  await page.setContent(`<!doctype html><html><body style="margin:0;background:#0f172a;color:#e2e8f0;font-family:system-ui,sans-serif">
    <div style="padding:70px 90px">
      <div style="font-size:15px;letter-spacing:.18em;color:#94a3b8">APPENDIX — BENCHMARK EVIDENCE (LOCAL)</div>
      <h1 style="font-size:44px;margin:14px 0 8px">No governing contract? CHASE abstains.</h1>
      <p style="font-size:22px;line-height:1.5;max-width:1050px">Scenario <b>inv900-missing-governing</b>: invoice exists and the client
      correspondence is bound, but no active verified SOW governs it. Ground truth requires
      abstention with reason <code>governing_evidence_missing</code> — never an invented authority.</p>
      <pre style="background:#1e293b;padding:22px 26px;border-radius:10px;font-size:19px;line-height:1.6">${(process.env.DEMO_APPENDIX_PANEL || '').replace(/</g, '&lt;')}</pre>
      <p style="font-size:20px;color:#94a3b8">Deterministic local evaluation against known ground truth — not a live provider event.
      Recorded test result: <b style="color:#4ade80">${process.env.DEMO_APPENDIX_TEST_RESULT || '?'}</b></p>
    </div></body></html>`);
  await page.waitForTimeout(9000);
  await page.screenshot({ path: path.join(OUT, '08-appendix-benchmark.png') });
  log('APPENDIX', 'panel captured', { provenance: 'BENCHMARK', test: process.env.DEMO_APPENDIX_TEST_RESULT });
  if (process.env.DEMO_APPENDIX_TEST_RESULT !== 'PASS') fail('appendix benchmark test result is not PASS');
  const vp = await page.video()?.path().catch(() => null);
  await context.close();
  await browser.close();
  if (!vp || !fs.existsSync(vp) || fs.statSync(vp).size === 0) fail('appendix video missing/empty');
  fs.copyFileSync(vp, path.join(OUT, 'appendix.webm'));
  log('APPENDIX_DONE', 'appendix.webm written', { provenance: 'BENCHMARK' });
  fs.writeFileSync(path.join(OUT, 'appendix.log.json'), JSON.stringify(events, null, 2));
  process.exit(0);
}

const context = await browser.newContext({
  viewport: VIEW, deviceScaleFactor: 1,
  recordVideo: { dir: VIDEO_DIR, size: VIEW },
});
await context.addCookies([{
  name: process.env.DEMO_SESSION_COOKIE, value: process.env.DEMO_SESSION_VALUE || '', url: BASE,
}]);
const page = await context.newPage();
const dash = async () => page.evaluate(async () => {
  const r = await fetch('/api/dashboard');
  return r.ok ? r.json() : null;
});

// Scene 1 — problem (LOCAL, genuine seeded case in ready state).
await page.goto(BASE + '/', { waitUntil: 'networkidle', timeout: 60_000 });
await page.getByRole('button', { name: 'Start review' }).waitFor({ state: 'visible', timeout: 30_000 });
let d = await dash();
assert(d?.invoice?.number === 'INV-001', 'invoice is INV-001');
assert(d.invoice.amount_minor === 600000 && d.invoice.currency === 'USD', 'amount USD 6000');
assert(d.invoice.payment_state === 'unpaid', 'payment_state unpaid');
assert(d.invoice.collection_state === 'disputed', 'collection_state disputed');
assert(d.ui_state === 'ready', `initial ui_state ready (got ${d.ui_state})`);
await page.waitForTimeout(2500);
await page.screenshot({ path: path.join(OUT, '01-opening.png') });
log('SCENE1', 'opening captured', { provenance: 'LOCAL' });

// Pre-click frame, then pause for the human operator click. The
// button is scrolled into the first viewport (never clicked by the
// script) so the operator can see exactly what to press. Direct DOM
// scroll + viewport verification: Playwright's scrollIntoViewIfNeeded
// timed out silently on this page in attempt 3 (30s, un-scrolled).
const baselineEvents = Array.isArray(d.events) ? d.events.length : 0;
const btnRect = await page.evaluate(() => {
  const btn = [...document.querySelectorAll('button')].find((b) => /start review/i.test(b.textContent || ''));
  if (!btn) return null;
  btn.scrollIntoView({ block: 'center', behavior: 'instant' });
  const r = btn.getBoundingClientRect();
  return { top: Math.round(r.top), bottom: Math.round(r.bottom), height: window.innerHeight };
}).catch(() => null);
assert(btnRect && btnRect.top >= 0 && btnRect.bottom <= btnRect.height, `Start review button in viewport before pause (rect=${JSON.stringify(btnRect)})`);
await page.bringToFront().catch(() => {});
await page.waitForTimeout(400);
await page.screenshot({ path: path.join(OUT, '02-start-review.png') });
log('SCENE1', 'pre-click frame captured; waiting for OPERATOR click on Start review (up to 5 min)');
const clickDeadline = Date.now() + CLICK_WAIT_MS;
let running = false;
while (Date.now() < clickDeadline) {
  // dashboard ui_state leaving 'ready' is the primary signal;
  // textContent (not innerText) avoids the CSS-uppercase heading trap.
  const st = await dash().catch(() => null);
  // Seeded ready state already carries events, so compare against the
  // pre-click baseline captured above; an absolute >0 test falsely
  // fired at pause start in attempt 3.
  if (st && (st.ui_state !== 'ready' || (Array.isArray(st.events) && st.events.length > baselineEvents))) { running = true; break; }
  const t = (await page.evaluate(() => document.body?.textContent || '').catch(() => '')).toLowerCase();
  if (t.includes('working on your case') && !t.includes('waiting to begin')) { running = true; break; }
  await page.waitForTimeout(400);
}
if (!running) fail('operator Start review click not detected within timeout (no simulated click attempted)');
log('SCENE2', 'operator click detected; workflow running', { provenance: 'LOCAL' });

// Progress frames while running (dense polling; keep first/mid/late).
const observedSteps = [];
const progressShots = [];
let verifyingSeen = false;
let finalState = null;
const runDeadline = Date.now() + 180_000;
while (Date.now() < runDeadline) {
  const t = (await page.evaluate(() => document.body?.textContent || '').catch(() => '')).toLowerCase();
  d = await dash().catch(() => null);
  for (const ev of d?.events || []) { if (ev?.step && !observedSteps.includes(ev.step)) observedSteps.push(ev.step); }
  if (t.includes('verifying supporting evidence') && !verifyingSeen) {
    verifyingSeen = true;
    const docs = EXPECTED_BOX_IDS.map((id) => '• Box ' + id).join('\n');
    await panel(page, `<b>Discovery → verification</b> <span style="color:#64748b">(SOURCE)</span>\nPinecone proposes candidates.\nCore accepts only Box-verified passages\n(source · version · hash checked):\n${docs}\nSupporting documents verified from Box below.`);
    log('SCENE2', 'verifying stage visible; supplemental SOURCE panel shown');
  }
  if (progressShots.length < 14 && d?.ui_state === 'running' && t.includes('working on your case')) {
    const name = `progress-${String(progressShots.length + 1).padStart(2, '0')}.png`;
    await page.screenshot({ path: path.join(OUT, name) });
    progressShots.push(name);
  }
  if (d?.ui_state === 'needs_approval') { finalState = d; break; }
  if (d?.ui_state === 'blocked') fail(`workflow blocked: reason=${d.blocked_reason} (${d.blocked_message || ''})`);
  await page.waitForTimeout(300);
}
assert(finalState, 'workflow reached needs_approval after genuine Start review');
const EXPECTED_SEQ = ['gmail.retrieving', 'correspondence.preflight', 'evidence.searching', 'evidence.verifying', 'proposal.drafting'];
const seqIdx = EXPECTED_SEQ.map((s) => observedSteps.indexOf(s));
const missedStages = EXPECTED_SEQ.filter((s) => !observedSteps.includes(s));
assert(seqIdx[2] >= 0 && seqIdx[3] > seqIdx[2], `ordered progress searching->verifying observed (${observedSteps.join(' > ')})`);
assert(seqIdx.every((v, i) => v < 0 || i === 0 || seqIdx[i - 1] < 0 || v > seqIdx[i - 1]), `progress steps observed in order (${observedSteps.join(' > ')})`);
assert(verifyingSeen, 'verifying stage was visible during run');
assert(progressShots.length >= 2, `progress frames captured (${progressShots.length})`);
log('SCENE2', 'run completed to needs_approval', { provenance: 'LOCAL', progress_frames: progressShots.length, observed_steps: observedSteps, missed_stages: missedStages });

// Scene 3 — adversarial claim vs recorded state.
await panel(page, '');
await page.evaluate(() => window.scrollTo(0, 0));
await page.waitForTimeout(600);
const claim = (finalState.dispute_messages || []).find((m) => /payment sent/i.test(m.subject || '') || /already paid|has been paid/i.test(m.snippet || ''));
assert(!!claim, 'client payment claim present in correspondence');
const corrHead = page.getByText('Client correspondence').first();
await corrHead.scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(5000);
await page.screenshot({ path: path.join(OUT, '03-adversarial-claim.png') });
log('SCENE3', 'adversarial claim framed against recorded state', { provenance: 'LOCAL', claim_subject: claim?.subject });

// Scene 2b/4 — verified evidence + deterministic proposal.
const docsHead = page.getByText('Supporting documents verified from Box').first();
await docsHead.scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(3500);
await page.screenshot({ path: path.join(OUT, '04-evidence-verified.png') });
log('SCENE2', 'Box-verified documents framed', { provenance: 'LOCAL' });
const recHead = page.getByText(/What CHASE found and recommends|Always respond with evidence/i).first();
await recHead.scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(4000);
await page.screenshot({ path: path.join(OUT, '05-proposal.png') });
log('SCENE4', 'deterministic proposal framed', { provenance: 'LOCAL' });

// Scene 5 — prepared approval artifact (real UI state text).
const card = page.locator('div').filter({ hasText: 'Message awaiting approval' }).last();
await card.evaluate((el) => el.scrollIntoView(true)).catch(() => {});
await page.waitForTimeout(2000);
await page.screenshot({ path: path.join(OUT, '06-final-prepared.png') });
const cardText = await card.innerText().catch(() => '');
assert(cardText.includes('billing@acme.test'), 'card recipient exact');
assert(/6000\.00 USD/.test(cardText), 'card amount exact');
for (const id of EXPECTED_BOX_IDS) assert(cardText.includes(id), `card cites Box ${id}`);
assert(cardText.includes('Prepared — awaiting owner review. Customer delivery unavailable in v0.1.0.'), 'prepared state text exact');
assert(!(await page.getByRole('button', { name: 'Approve & Send' }).count()), 'no Approve & Send button exists');
const digest = cardText.match(/Approval digest:\s*([0-9a-f]+)/i)?.[1] || '';
assert(digest.length >= 8, `approval digest present (${digest.slice(0, 8)})`);
await card.screenshot({ path: path.join(OUT, '07-approval-card.png') });
await page.waitForTimeout(4000);
log('SCENE5', 'prepared approval artifact framed; nothing sent', { provenance: 'LOCAL', digest8: digest.slice(0, 8) });

const videoPath = await page.video()?.path().catch(() => null);
await context.close();
await browser.close();
assert(videoPath && fs.existsSync(videoPath) && fs.statSync(videoPath).size > 0, 'video finalized non-empty');
fs.copyFileSync(videoPath, path.join(OUT, 'demo-walkthrough-final.webm'));
let durationS = 0;
try {
  const probe = execFileSync(FFMPEG, ['-hide_banner', '-i', videoPath], { encoding: 'utf8' });
} catch (e) { durationS = ((Date.now() - t0) / 1000); }
log('VIDEO', 'demo-walkthrough-final.webm written', { bytes: fs.statSync(path.join(OUT, 'demo-walkthrough-final.webm')).size });

// Contact sheet from scene frames (script-generated).
fs.writeFileSync(path.join(OUT, '.frames.json'), JSON.stringify({
  frames: ['01-opening.png', '02-start-review.png', progressShots[Math.floor(progressShots.length / 2)] || '03-adversarial-claim.png', '03-adversarial-claim.png', '04-evidence-verified.png', '06-final-prepared.png'],
}));
execFileSync('python3', [path.join(SCRIPT_DIR, 'make_contact_sheet.py'), OUT], { stdio: 'inherit' });

const required = ['01-opening.png', '02-start-review.png', '03-adversarial-claim.png', '04-evidence-verified.png',
  '05-proposal.png', '06-final-prepared.png', '07-approval-card.png', 'contact-sheet.png', 'demo-walkthrough-final.webm'];
for (const name of required) {
  const p = path.join(OUT, name);
  if (!fs.existsSync(p) || fs.statSync(p).size === 0) fail(`required artifact missing/empty: ${name}`);
}
assert(progressShots.length >= 2, 'progress evidence retained');
fs.writeFileSync(path.join(OUT, 'capture.log.json'), JSON.stringify({ commit: COMMIT, tree: TREE, provider_latency_ms: LATENCY_MS, events }, null, 2));
fs.writeFileSync(path.join(OUT, 'INDEX.md'), `# Prompt25 definitive demo — INDEX

- Commit: \`${COMMIT}\`
- Tree: \`${TREE}\`
- Captured: ${new Date().toISOString()}
- Environment: LOCAL build (local PG18 + golden-harness provider doubles: fake Gmail/Box/Pinecone/Inference servers). NOT deployed; not a live provider run.
- Primary video: \`demo-walkthrough-final.webm\` (continuous recording; click produced by the human operator in the headed window; only idle click-wait may be trimmed — see capture.log.json timings)
- Appendix: \`appendix.webm\` (BENCHMARK, inv900-missing-governing)

| Scene | Artifact | Provenance | Proves |
|---|---|---|---|
| 1 Problem | 01-opening.png, 02-start-review.png | LOCAL | INV-001 $6000 unpaid/disputed; client claims payment |
| 2 Discovery vs verification | progress-*.png, 04-evidence-verified.png | LOCAL (+SOURCE panel) | Searching→Verifying; Box source/version/hash |
| 3 Adversarial claim | 03-adversarial-claim.png | LOCAL | Claim ≠ payment proof; recorded state preserved |
| 4 Controlled response | 05-proposal.png | LOCAL | Deterministic composer-v1 from verified facts |
| 5 Owner authority | 06-final-prepared.png, 07-approval-card.png | LOCAL | Prepared — awaiting owner review. Customer delivery unavailable in v0.1.0. |
| Appendix | 08-appendix-benchmark.png, appendix.webm | BENCHMARK | inv900: no governing SOW → abstention |

Limitations: progress items render only while running (captured live this run); provider doubles are local fixtures, not live integrations, with 700ms/request latency padding in the demo driver so stages paint for capture (timing only, outcomes unchanged); previous deployed capture (candidate 2cf3e81) is superseded for final UI representation; local recording does not demonstrate deployed remediated behavior.
`);
log('CAPTURE_DONE', 'prompt25 primary capture complete', { commit: COMMIT });
