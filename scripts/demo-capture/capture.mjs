// CHASE Hackmas demo capture: 4 ordered screenshots + continuous video
// of the live operator sequence, ending at the UNSENT approval card.
// Never clicks Approve & Send or Start review. No credentials in code:
// the operator signs in manually in the headed window when prompted.
import { chromium } from 'playwright-core';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const BASE = process.env.DEMO_BASE_URL || 'https://chase-core.fly.dev';
const OUT = path.resolve(process.env.DEMO_OUT_DIR || 'demo-artifacts');
const VIDEO_DIR = path.join(OUT, 'video');
const CHROME = process.env.CHROME_PATH ||
  path.join(os.homedir(), '.cache/ms-playwright/chromium-1259/chrome-linux64/chrome');
const VIEW = { width: 1600, height: 1000 };
const LOGIN_WAIT_MS = 600_000;

fs.mkdirSync(VIDEO_DIR, { recursive: true });
const log = (...a) => console.log(new Date().toISOString(), ...a);
const shot = async (page, name) => {
  const p = path.join(OUT, name);
  await page.screenshot({ path: p });
  log('SHOT', name);
  return p;
};
const bodyText = (page) => page.evaluate(() => document.body?.innerText || '');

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

// Step 1: landing/login state.
await page.goto(BASE + '/', { waitUntil: 'networkidle', timeout: 60_000 });
await page.waitForTimeout(1500);
await shot(page, '01-landing.png');
log('STEP1 landing captured; waiting for operator Google sign-in (up to 10 min)...');
log('ACTION REQUIRED: sign in as ask@pithomlabs.com in the opened browser window. Capture resumes automatically.');

// Auth pause: poll until the app shell shows the case list. No input automation.
const deadline = Date.now() + LOGIN_WAIT_MS;
let authed = false;
while (Date.now() < deadline) {
  const t = await bodyText(page).catch(() => '');
  if (/INV-001/.test(t) && !page.url().includes('accounts.google')) { authed = true; break; }
  await page.waitForTimeout(3000);
}
if (!authed) { console.error('ERROR: login timeout — no authenticated session detected'); process.exit(2); }
log('AUTH detected (dashboard/case list visible)');

// Step 2: open INV-001 case; capture completed progress.
const caseEl = page.getByText(/INV-001/).first();
await caseEl.scrollIntoViewIfNeeded().catch(() => {});
await caseEl.click({ timeout: 15_000 });
await page.waitForTimeout(2500);
await page.getByText(/Message awaiting approval/).waitFor({ state: 'visible', timeout: 60_000 })
  .catch(async () => { log('WARN: approval card text not yet visible after case open'); });
log('STEP2 case opened');
// Progress items sit above the fold in the case view: go to top, then
// scroll the PROGRESS block into view so all 8 items are in frame.
await page.evaluate(() => window.scrollTo(0, 0));
await page.waitForTimeout(600);
const prog = page.getByText(/PROGRESS|Working on your case/i).first();
await prog.scrollIntoViewIfNeeded().catch(() => {});
await page.evaluate(() => window.scrollBy(0, -80));
await page.waitForTimeout(800);
await shot(page, '02-case-progress.png');

// Step 3: approval card legible (element screenshot) + assertions.
const card = page.locator('div').filter({ hasText: 'Message awaiting approval' }).last();
await card.scrollIntoViewIfNeeded().catch(() => {});
await page.waitForTimeout(800);
const cardText = await card.innerText().catch(() => '');
for (const needle of ['billing@acme.test', 'INV-001', '6000']) {
  if (!cardText.includes(needle)) { console.error(`ERROR: approval card missing expected text: ${needle}`); process.exit(3); }
}
const digest = cardText.match(/Approval digest:\s*([0-9a-f]+)/i)?.[1] || '(not found)';
log('APPROVAL CARD OK recipient/subject/amount present; digest prefix:', digest.slice(0, 8));
await card.screenshot({ path: path.join(OUT, '03-approval-card.png') });
log('SHOT 03-approval-card.png (element capture)');

// Step 4: UNSENT overlay caption (DOM overlay only; no server mutation), final stop state.
await page.evaluate(() => {
  const bar = document.createElement('div');
  bar.id = 'demo-unsent-bar';
  bar.textContent = 'UNSENT — customer delivery unavailable in this build · Approval request only — no customer message has been sent';
  bar.style.cssText = 'position:fixed;left:0;right:0;bottom:0;z-index:2147483647;background:#b91c1c;color:#fff;font:700 22px/1.4 system-ui,sans-serif;text-align:center;padding:14px 20px;';
  document.body.appendChild(bar);
});
await card.evaluate((el) => el.scrollIntoView(true)).catch(() => {});
await page.waitForTimeout(1200);
await shot(page, '04-final-stop-unsent.png');
log('STEP4 final stop state captured with UNSENT overlay; Approve & Send was NOT clicked');

const videoPath = await page.video()?.path().catch(() => null);
await context.close();
await browser.close();
log('VIDEO', videoPath);
log('CAPTURE_DONE artifacts in', OUT);
