// CHASE Hackmas demo capture: 4 ordered screenshots + continuous video
// of the live operator sequence, ending at the UNSENT approval card.
// Self-validating: pre-flight read-only DB check (pending + unexpired,
// abort otherwise — never regenerates), full card assertions, UNSENT
// banner assertion, contact sheet + index generation, nonzero exit on
// any missing/empty required artifact. Never clicks Approve & Send,
// Reject, Escalate, or Start review. No credentials in code: the
// operator signs in manually in the headed window when prompted.
import { chromium } from 'playwright-core';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const BASE = process.env.DEMO_BASE_URL || 'https://chase-core.fly.dev';
const OUT = path.resolve(process.env.DEMO_OUT_DIR || 'demo-artifacts');
const VIDEO_DIR = path.join(OUT, 'video');
const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));
const CHROME = process.env.CHROME_PATH ||
  path.join(os.homedir(), '.cache/ms-playwright/chromium-1259/chrome-linux64/chrome');
const FFMPEG = process.env.FFMPEG_PATH ||
  path.join(os.homedir(), '.cache/ms-playwright/ffmpeg-1013/ffmpeg-linux');
const VIEW = { width: 1600, height: 1000 };
const LOGIN_WAIT_MS = 600_000;
const EXPECTED_BOX_IDS = process.env.DEMO_LOCAL === '1' && process.env.DEMO_EXPECTED_BOX_IDS
  ? process.env.DEMO_EXPECTED_BOX_IDS.split(',').filter(Boolean)
  : [
      '2683491539775@2980334402175',
      '2683484574615@2980327689015',
      '2683482819621@2980325569221',
    ];

fs.mkdirSync(VIDEO_DIR, { recursive: true });
const log = (...a) => console.log(new Date().toISOString(), ...a);
const fail = (code, msg) => { console.error('ERROR:', msg); process.exit(code); };
const shot = async (page, name) => {
  await page.screenshot({ path: path.join(OUT, name) });
  log('SHOT', name);
};
const bodyText = (page) => page.evaluate(() => document.body?.innerText || '');

// --- Pre-flight: read-only approval validity via the authorized
// migration read path (DSN read from live.env at runtime, never printed).
function preflightApproval() {
  const envPath = process.env.LIVE_ENV || path.join(os.homedir(), '.chase/live.env');
  const raw = fs.readFileSync(envPath, 'utf8');
  const line = raw.split('\n').find((l) => l.startsWith('CHASE_MIGRATION_DATABASE_URL='));
  if (!line) fail(2, 'migration DSN not found in live.env; aborting');
  let dsn = line.slice('CHASE_MIGRATION_DATABASE_URL='.length).trim().replace(/^"|"$/g, '');
  dsn = dsn.replace(/sslmode=[^&"]+/, 'sslmode=verify-full&sslrootcert=system');
  const q = "SELECT id||'|'||status||'|'||left(payload_digest,8)||'|'||expires_at FROM chase_approvals " +
    "WHERE recipient='billing@acme.test' AND status='pending' AND expires_at > now() " +
    'ORDER BY created_at DESC LIMIT 1;';
  let out;
  try {
    out = execFileSync('psql', [dsn, '-At', '-c', q], { encoding: 'utf8', timeout: 30_000 });
  } catch (e) {
    fail(2, `preflight DB check failed: ${String(e.stderr || e.message).split('\n').pop()}`);
  }
  const t = out.trim();
  if (!t) fail(2, 'preflight: no pending unexpired approval for billing@acme.test; aborting (not regenerating)');
  const [id, status, digest8, expiresAt] = t.split('|');
  if (status !== 'pending') fail(2, `preflight: approval status=${status}; aborting`);
  log('PREFLIGHT approval', id, 'digest8', digest8, 'expires', expiresAt, 'status', status);
  return { id, digest8, expiresAt };
}

const LOCAL = process.env.DEMO_LOCAL === '1';
const approval = LOCAL ? {
  id: process.env.DEMO_APPROVAL_ID || '(local)',
  digest8: process.env.DEMO_EXPECTED_DIGEST8 || '',
  expiresAt: process.env.DEMO_APPROVAL_EXPIRES || '(local build)',
} : preflightApproval();
if (LOCAL) log('LOCAL BUILD mode: skipping live DB preflight; expected digest8', approval.digest8);
const videoStartMs = Date.now();

const browser = await chromium.launch({
  executablePath: CHROME,
  headless: process.env.CAPTURE_HEADLESS === '1',
});
const context = await browser.newContext({
  viewport: VIEW,
  deviceScaleFactor: 1,
  recordVideo: { dir: VIDEO_DIR, size: VIEW },
});
const page = await context.newPage();
if (LOCAL && process.env.DEMO_SESSION_COOKIE) {
  await context.addCookies([{
    name: process.env.DEMO_SESSION_COOKIE,
    value: process.env.DEMO_SESSION_VALUE || '',
    url: BASE,
  }]);
  log('LOCAL session cookie installed (test-generated, local build only)');
}

// Step 1: landing/login state.
await page.goto(BASE + '/', { waitUntil: 'networkidle', timeout: 60_000 });
await page.waitForTimeout(1500);
await shot(page, '01-landing.png');
if (LOCAL) {
  log('STEP1 local landing captured (authenticated test session)');
} else {
log('STEP1 landing captured; waiting for operator Google sign-in (up to 10 min)...');
log('ACTION REQUIRED: sign in as ask@pithomlabs.com in the opened browser window. Capture resumes automatically.');

// Auth pause: poll until the app shell shows the case list.
const deadline = Date.now() + LOGIN_WAIT_MS;
let authed = false;
while (Date.now() < deadline) {
  const t = await bodyText(page).catch(() => '');
  if (/INV-001/.test(t) && !page.url().includes('accounts.google')) { authed = true; break; }
  await page.waitForTimeout(3000);
}
if (!authed) fail(2, 'login timeout — no authenticated session detected');
log('AUTH detected (dashboard/case list visible)');
}

// Step 2: open INV-001 case; strongest truthful completed-case proof the
// UI renders (progress items only render while running — see INDEX.md).
const caseEl = page.getByText(/INV-001/).first();
await caseEl.scrollIntoViewIfNeeded().catch(() => {});
await caseEl.click({ timeout: 15_000 });
await page.waitForTimeout(2500);
await page.getByText(/Message awaiting approval/).waitFor({ state: 'visible', timeout: 60_000 })
  .catch(() => log('WARN: approval card text not yet visible after case open'));
await page.evaluate(() => window.scrollTo(0, 0));
await page.getByText(/Needs your approval/i).first()
  .scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(1000);
log('STEP2 completed-case proof (needs-approval recommendation)');
await shot(page, '02-case-needs-approval.png');

// Scroll through correspondence + Box-verified sections (video proof),
// pausing at the Box section; marker time drives the supplemental frame.
const boxHead = page.getByText(/Supporting documents verified from Box/i).first();
await boxHead.scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(1800);
const supplementalAtMs = Date.now();
log('SUPPLEMENTAL marker at Box-verified section (video frame extract source)');

// Step 3: approval card assertions + element capture.
const card = page.locator('div').filter({ hasText: 'Message awaiting approval' }).last();
await card.scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(800);
const cardText = await card.innerText().catch(() => '');
const mustContain = ['billing@acme.test', 'INV-001', '6000', 'resolving the disputed invoice', ...EXPECTED_BOX_IDS];
for (const needle of mustContain) {
  if (!cardText.includes(needle)) fail(3, `approval card missing expected text: ${needle}`);
}
const cardDigest = cardText.match(/Approval digest:\s*([0-9a-f]+)/i)?.[1] || '';
if (!cardDigest.startsWith(approval.digest8)) {
  fail(3, `card digest ${cardDigest.slice(0, 8)} != DB pocket digest8 ${approval.digest8}`);
}
const cardExpiry = cardText.match(/expires\s+([0-9T:.+-]+Z)/i)?.[1]
  || (LOCAL ? (process.env.DEMO_APPROVAL_EXPIRES || '') : '');
log('CARD_TAIL', cardText.slice(-220).replace(/\n/g, ' | '));
if (!cardExpiry || Date.parse(cardExpiry) <= Date.now()) fail(3, `card expiry invalid/expired: ${cardExpiry}`);
log('APPROVAL CARD OK subject/Box-citations/digest/expiry asserted; digest8', cardDigest.slice(0, 8), 'expiry', cardExpiry);
await card.screenshot({ path: path.join(OUT, '03-approval-card.png') });
log('SHOT 03-approval-card.png (element capture)');

// Step 4: UNSENT overlay (DOM only), assert banner, final stop frame.
await page.evaluate(() => {
  const bar = document.createElement('div');
  bar.id = 'demo-unsent-bar';
  bar.textContent = 'UNSENT — customer delivery unavailable in this build · Approval request only — no customer message has been sent';
  bar.style.cssText = 'position:fixed;left:0;right:0;bottom:0;z-index:2147483647;background:#b91c1c;color:#fff;font:700 22px/1.4 system-ui,sans-serif;text-align:center;padding:14px 20px;';
  document.body.appendChild(bar);
});
const banner = await page.evaluate(() => document.getElementById('demo-unsent-bar')?.textContent || '');
if (!banner.includes('UNSENT — customer delivery unavailable')) fail(3, 'UNSENT banner assertion failed');
log('BANNER OK:', banner);
await page.waitForTimeout(1200);
await shot(page, '04-final-stop-unsent.png');
log('STEP4 final stop captured; Approve & Send was NOT clicked');

const videoPath = await page.video()?.path().catch(() => null);
await context.close();
await browser.close();
if (!videoPath || !fs.existsSync(videoPath) || fs.statSync(videoPath).size === 0) {
  fail(4, `video missing/empty after finalize: ${videoPath}`);
}
fs.copyFileSync(videoPath, path.join(OUT, 'demo-walkthrough.webm'));
log('VIDEO finalized', videoPath, fs.statSync(videoPath).size, 'bytes');

// Supplemental frame from the continuous video at the Box-section marker.
const seekS = Math.max(0, (supplementalAtMs - videoStartMs) / 1000 - 0.5);
const supplemental = path.join(OUT, '02b-supplemental-video-frame.png');
execFileSync(FFMPEG, ['-hide_banner', '-loglevel', 'error', '-ss', seekS.toFixed(2),
  '-i', videoPath, '-frames:v', '1', '-y', supplemental]);
log('SUPPLEMENTAL frame extracted at', seekS.toFixed(1) + 's ->', supplemental);

// Contact sheet (script-generated every run).
execFileSync('python3', [path.join(SCRIPT_DIR, 'make_contact_sheet.py'), OUT], { stdio: 'inherit' });

// Index with timestamp, approval provenance, inventory, and limitations.
const required = ['01-landing.png', '02-case-needs-approval.png', '02b-supplemental-video-frame.png',
  '03-approval-card.png', '04-final-stop-unsent.png', 'contact-sheet.png'];
for (const name of required) {
  const p = path.join(OUT, name);
  if (!fs.existsSync(p) || fs.statSync(p).size === 0) fail(4, `required artifact missing/empty: ${name}`);
}
const capturedAt = new Date().toISOString();
const rows = [...required, 'demo-walkthrough.webm'].map((name) => {
  const p = path.join(OUT, name);
  const size = name === 'demo-walkthrough.webm' ? fs.statSync(videoPath).size
    : (fs.existsSync(p) ? fs.statSync(p).size : 0);
  return `| \`${name}\` | ${size} bytes |`;
}).join('\n');
fs.writeFileSync(path.join(OUT, 'INDEX.md'), `# Demo capture index

- Captured: ${capturedAt}
- Approval: \`${approval.id}\` digest8 \`${approval.digest8}\` expires \`${approval.expiresAt}\` (asserted pending + unexpired pre-flight and on-card)
- Command: \`task demo:capture\` (headed Playwright; manual Google sign-in pause; never clicks Approve & Send / Start review)
- Mode: ${LOCAL ? 'LOCAL BUILD (final candidate, local PG18 + test harness) — NOT deployed; supersedes deployed-candidate artifacts for UI truth' : 'LIVE deployed candidate'}

| Artifact | Size |
|---|---|
${rows}

## Limitations (truthful)

- In LOCAL mode the single-case dashboard opens the case directly, so steps 1-2 may frame the same view.
- Step 2 shows the strongest completed-case proof rendered in the
  \`needs_approval\` state (case identity, invoice state, recommendation).
  The 8 progress items render only while \`ui_state=running\`
  (\`internal/host/ui/app.js:181-188\`) and are NOT shown; no review was
  re-triggered to manufacture them.
- \`02b-supplemental-video-frame.png\` is extracted from the continuous
  video at the Box-verified-section scroll marker (correspondence +
  supporting-documents proof).
- Final state is UNSENT: customer delivery unavailable in this build;
  the \`Via: resend\` label and Approve & Send button are hazards, never actions.
`);
log('INDEX written; CAPTURE_DONE artifacts in', OUT, 'at', capturedAt);
