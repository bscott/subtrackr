// Pages are styled without any outside network access (#174). The stylesheet
// is built from Tailwind and served by SubTrackr, so a blocked or unreachable
// CDN must not leave a page unstyled. Every request to another host is
// aborted and counted; the logo's rendered height proves the Tailwind classes
// applied.
const { test, expect } = require('@playwright/test');

const PAGES = [
  { path: '/', logoHeight: 32 },
  { path: '/subscriptions', logoHeight: 32 },
  { path: '/analytics', logoHeight: 32 },
  { path: '/calendar', logoHeight: 32 },
  { path: '/settings', logoHeight: 32 },
  { path: '/login', logoHeight: 48 },
  { path: '/forgot-password', logoHeight: 48 },
];

for (const { path, logoHeight } of PAGES) {
  test(`${path} is styled with no outside network access`, async ({ page, baseURL }) => {
    const ownHost = new URL(baseURL).host;
    const outside = [];
    await page.route('**/*', (route) => {
      const url = new URL(route.request().url());
      if (url.host === ownHost) return route.continue();
      outside.push(url.href);
      return route.abort('internetdisconnected');
    });

    const stylesheet = page.waitForResponse((r) => new URL(r.url()).pathname === '/static/css/tailwind.css');
    await page.goto(path);
    expect((await stylesheet).status()).toBe(200);

    const logo = page.locator('img[alt="SubTrackr"]').first();
    await expect(logo).toBeVisible();
    const box = await logo.boundingBox();
    expect(Math.round(box.height)).toBe(logoHeight);
    expect(outside, 'requests to other hosts').toEqual([]);
  });
}
