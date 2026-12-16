// @ts-check
// A fresh install has no login. The dashboard and Settings warn until one is
// set up; the other pages stay quiet. The warning can be hidden for 30 days in one browser, or turned off for good from
// the banner or Settings > Security. Runs against a private server, whose login
// is off, so the shared server's settings are not touched.
const { test, expect } = require('./helpers/settings-server');

const WARN_PAGES = ['/', '/settings'];
const QUIET_PAGES = ['/subscriptions', '/analytics', '/calendar'];

test('the dashboard and Settings warn while login is off and link to the login settings', async ({ page }) => {
  for (const path of WARN_PAGES) {
    await page.goto(path);
    const warning = page.locator('[data-auth-warning]');
    await expect(warning, path).toBeVisible();
    await expect(warning, path).toContainText('Login is off.');
  }
  await expect(page.locator('#security [data-login-off-notice]')).toContainText('Login is off.');
  for (const path of QUIET_PAGES) {
    await page.goto(path);
    await expect(page.locator('img[alt="SubTrackr"]').first(), path).toBeVisible();
    await expect(page.locator('[data-auth-warning]'), path).toHaveCount(0);
  }

  await page.goto('/');

  await page.locator('[data-auth-warning] a', { hasText: 'Turn on login' }).click();
  await expect(page).toHaveURL(/\/settings#security$/);
  await expect(page.locator('#security #auth-toggle')).toBeAttached();
});

test('hiding the warning lasts across pages and reloads', async ({ page }) => {
  await page.goto('/');
  await page.locator('[data-auth-warning-dismiss]').click();
  await expect(page.locator('[data-auth-warning]')).toHaveCount(0);

  await page.goto('/settings');
  await expect(page.locator('[data-auth-warning]')).toHaveCount(0);
  const hiddenUntil = Number(await page.evaluate(() => localStorage.getItem('subtrackr-auth-warning-hidden-until')));
  expect(hiddenUntil - Date.now()).toBeGreaterThan(29 * 24 * 60 * 60 * 1000);

  // Once the 30 days are over it shows again.
  await page.evaluate(() => localStorage.setItem('subtrackr-auth-warning-hidden-until', String(Date.now() - 1)));
  await page.reload();
  await expect(page.locator('[data-auth-warning]')).toBeVisible();
});

test.describe('turning the warning off for good', () => {
  // The private server is shared by the tests in this worker, so put the
  // setting back afterwards.
  test.afterEach(async ({ request }) => {
    const res = await request.post('/api/settings/auth-warning', { form: { enabled: 'true' }, headers: { 'HX-Request': 'true' } });
    expect(res.ok()).toBeTruthy();
  });

  test("\"Don't show again\" hides it in every browser until Settings turns it back on", async ({ page, browser, baseURL }) => {
    await page.goto('/');
    await page.locator('[data-auth-warning-off]').click();
    await expect(page.locator('[data-auth-warning]')).toHaveCount(0);

    // A different browser, with nothing in localStorage, doesn't see it either.
    const other = await browser.newContext({ baseURL });
    const otherPage = await other.newPage();
    for (const path of WARN_PAGES) {
      await otherPage.goto(path);
      await expect(otherPage.locator('[data-auth-warning]'), path).toHaveCount(0);
    }
    await other.close();

    // Settings > Security still says login is off, next to the switch.
    await page.goto('/settings#security');
    await expect(page.locator('#security [data-login-off-notice]')).toContainText('Login is off.');
    const toggle = page.locator('#auth-warning-toggle');
    await expect(toggle).not.toBeChecked();
    const saved = page.waitForResponse((r) => r.url().endsWith('/api/settings/auth-warning') && r.ok());
    await page.locator('label:has(#auth-warning-toggle)').click();
    await saved;
    await expect(toggle).toBeChecked();

    await page.goto('/');
    await expect(page.locator('[data-auth-warning]')).toBeVisible();
  });

  test('a request from another site cannot turn it off', async ({ request, page }) => {
    const res = await request.post('/api/settings/auth-warning', { form: { enabled: 'false' } });
    expect(res.status()).toBe(403);
    await page.goto('/');
    await expect(page.locator('[data-auth-warning]')).toBeVisible();
  });

  test('the Settings switch turns it off and hides the banner straight away', async ({ page }) => {
    await page.goto('/settings#security');
    await expect(page.locator('[data-auth-warning]')).toBeVisible();
    const toggle = page.locator('#auth-warning-toggle');
    await expect(toggle).toBeChecked();

    const saved = page.waitForResponse((r) => r.url().endsWith('/api/settings/auth-warning') && r.ok());
    await page.locator('label:has(#auth-warning-toggle)').click();
    await saved;
    await expect(page.locator('[data-auth-warning]')).toHaveCount(0);

    await page.reload();
    await expect(page.locator('#auth-warning-toggle')).not.toBeChecked();
    await expect(page.locator('[data-auth-warning]')).toHaveCount(0);
  });
});
