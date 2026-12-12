// @ts-check
// A fresh install has no login. Every page warns until one is set up, and the
// warning can be hidden for 30 days. Runs against a private server, whose login
// is off, so the shared server's settings are not touched.
const { test, expect } = require('./helpers/settings-server');

const PAGES = ['/', '/subscriptions', '/analytics', '/calendar', '/settings'];

test('every page warns while login is off and links to the login settings', async ({ page }) => {
  for (const path of PAGES) {
    await page.goto(path);
    const warning = page.locator('[data-auth-warning]');
    await expect(warning, path).toBeVisible();
    await expect(warning, path).toContainText('Login is off.');
  }

  await page.locator('[data-auth-warning] a', { hasText: 'Turn on login' }).click();
  await expect(page).toHaveURL(/\/settings#security$/);
  await expect(page.locator('#security #auth-toggle')).toBeAttached();
});

test('hiding the warning lasts across pages and reloads', async ({ page }) => {
  await page.goto('/');
  await page.locator('[data-auth-warning-dismiss]').click();
  await expect(page.locator('[data-auth-warning]')).toHaveCount(0);

  await page.goto('/subscriptions');
  await expect(page.locator('[data-auth-warning]')).toHaveCount(0);
  const hiddenUntil = Number(await page.evaluate(() => localStorage.getItem('subtrackr-auth-warning-hidden-until')));
  expect(hiddenUntil - Date.now()).toBeGreaterThan(29 * 24 * 60 * 60 * 1000);

  // Once the 30 days are over it shows again.
  await page.evaluate(() => localStorage.setItem('subtrackr-auth-warning-hidden-until', String(Date.now() - 1)));
  await page.reload();
  await expect(page.locator('[data-auth-warning]')).toBeVisible();
});
