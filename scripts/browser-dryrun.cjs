/* Real-Core local browser dry-run smoke driver (coding-agent local test only). */
const { chromium } = require('playwright');

async function main() {
  const url = process.env.CHASE_DRYRUN_URL;
  const mode = process.env.CHASE_DRYRUN_MODE || 'full';
  const chromePath = process.env.CHROME_BIN || '/usr/bin/google-chrome';
  if (!url) throw new Error('CHASE_DRYRUN_URL required');
  const browser = await chromium.launch({ executablePath: chromePath, headless: true, args: ['--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage'] });
  const context = await browser.newContext();
  const page = await context.newPage();
  page.on('dialog', async d => { await d.accept('Owner requested pause for review'); });
  try {
    await page.goto(url + '/', { waitUntil: 'domcontentloaded' });
    await page.getByText('Sign in with Google').waitFor({ timeout: 10000 });
    await page.getByRole('link', { name: 'Sign in with Google' }).click();
    await page.getByText('Acme Studio').waitFor({ timeout: 15000 });
    if (mode === 'blocked') {
      await page.getByText('Gmail authorization expired — reconnect the mailbox.').waitFor({ timeout: 10000 });
      await page.getByText('Needs attention').waitFor({ timeout: 10000 });
      console.log('BROWSER_DRYRUN_BLOCKED: PASS');
      return;
    }
    if (mode === 'retry') {
      const reqIds = [];
      page.on('request', r => {
        if (r.url().includes('/api/run-agent')) {
          try { reqIds.push(r.postDataJSON().request_id); } catch (e) { reqIds.push(''); }
        }
      });
      await page.getByText('Needs attention').waitFor({ timeout: 10000 });
      await page.getByText('Box document unverifiable').waitFor({ timeout: 10000 });
      await page.getByRole('button', { name: 'Start review' }).click();
      await page.getByText('Needs your approval').waitFor({ timeout: 30000 });
      if (!reqIds.length || !reqIds[0]) throw new Error('run-agent request missing request_id');
      console.log('RETRY_REQUEST_ID=' + reqIds[0]);
      console.log('BROWSER_DRYRUN_RETRY: PASS');
      return;
    }
    await page.getByText('Gmail: disconnected').waitFor({ timeout: 10000 }).catch(() => {});
    await page.locator('#connect-gmail').click();
    await page.getByText('Gmail: connected').waitFor({ timeout: 15000 });
    await page.locator('#sync-gmail').click();
    await page.getByText('Stranger question').waitFor({ timeout: 15000 });
    const row = page.locator('.row', { hasText: 'Stranger question' }).first();
    await row.getByRole('button', { name: 'Link to INV-001' }).click();
    await page.getByText('Stranger question').waitFor({ state: 'detached', timeout: 15000 });
    await page.reload({ waitUntil: 'domcontentloaded' });
    await page.getByText('Acme Studio').waitFor({ timeout: 15000 });
    if (await page.getByText('Stranger question').count() !== 0) {
      throw new Error('confirmed thread mapping was not persisted after reload');
    }
    await page.getByRole('button', { name: 'Start review' }).click();
    await page.getByText('Needs your approval').waitFor({ timeout: 30000 });
    await page.getByText('Supporting documents verified from Box').waitFor({ timeout: 10000 }).catch(async () => {
      await page.getByText('Supporting evidence verified from Box').waitFor({ timeout: 10000 });
    });
    await page.getByText('You are approving this exact recipient and message.').waitFor({ timeout: 10000 });
    await page.getByText('Approval digest:').waitFor({ timeout: 10000 });
    await page.getByRole('button', { name: 'Approve & Send' }).click();
    const deadline = Date.now() + 30000;
    let completed = false;
    while (Date.now() < deadline) {
      await page.waitForTimeout(500);
      await page.reload({ waitUntil: 'domcontentloaded' });
      if (await page.getByText('Completed').count() > 0) { completed = true; break; }
      if (await page.getByText('Needs attention').count() > 0) {
        const msg = await page.locator('body').innerText();
        throw new Error('workflow blocked instead of completed: ' + msg.slice(0, 1000));
      }
    }
    if (!completed) throw new Error('workflow did not reach Completed within timeout');
    await page.getByText('Gmail receipt:').waitFor({ timeout: 10000 });
    await page.reload({ waitUntil: 'domcontentloaded' });
    await page.getByText('Completed').waitFor({ timeout: 15000 });
    await page.getByText('Gmail receipt:').waitFor({ timeout: 10000 });
    console.log('BROWSER_DRYRUN_FULL: PASS');
  } catch (err) {
    try {
      const body = await page.locator('body').innerText();
      console.error('PAGE_TEXT_BEGIN\n' + body.slice(0, 4000) + '\nPAGE_TEXT_END');
      console.error('PAGE_URL=' + page.url());
    } catch (_) {}
    throw err;
  } finally {
    await browser.close();
  }
}

main().catch(err => { console.error(err && err.stack ? err.stack : String(err)); process.exit(1); });
