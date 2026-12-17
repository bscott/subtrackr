// @ts-check
// Controls stay reachable at common desktop widths (#176 and its kind). A page
// must not scroll sideways, and a per-subscription action (edit, duplicate,
// delete, or anything in an actions column) must sit inside the visible part
// of whatever box scrolls it: a button pushed past the edge of a scrolling
// table is invisible in practice, because that table's scrollbar can be
// thousands of pixels further down. Long data and German labels, which made
// the table wider than its box in #176, are part of every run.
//
// Runs against a private server so switching the language does not affect
// other specs.
const { test, expect } = require('./helpers/settings-server');
const { expectNoHorizontalOverflow } = require('./helpers/ux');

const PAGES = ['/', '/subscriptions', '/analytics', '/calendar', '/settings'];
const WIDTHS = [1024, 1280, 1536];
const LANGUAGES = ['en', 'de'];

// Per-subscription actions: these must never need sideways scrolling.
const ACTIONS = [
  '[data-actions-column] button',
  'button[hx-get^="/form/subscription/"]',
  'button[hx-delete^="/api/subscriptions/"]',
  'button[hx-post$="/duplicate"]',
].join(', ');

// Each worker has its own private server; seed it once.
let seeded = false;
async function seedWideRows(request) {
  if (seeded) return;
  const category = await request.post('/api/categories', { data: { name: 'Streaming and Entertainment Services' } });
  expect(category.ok()).toBeTruthy();
  const { id } = await category.json();
  for (let i = 1; i <= 3; i++) {
    const res = await request.post('/api/subscriptions', { form: {
      name: `Streaming Premium Family Plan ${i} With Every Extra Add-on`,
      cost: '1299.99', schedule: 'Monthly', status: 'Active', original_currency: 'USD',
      category_id: String(id),
      label: 'Shared with the whole household and two neighbours',
      customer_number: 'CUST-0000-1111-2222-3333',
      contract_number: 'CONTRACT-4444-5555-6666-7777',
      notes: 'Check the family plan price before renewing',
    } });
    expect(res.ok()).toBeTruthy();
  }
  seeded = true;
}

async function setLanguage(request, lang) {
  const res = await request.post('/api/settings/language', { form: { lang }, headers: { 'HX-Request': 'true' } });
  expect(res.ok(), `set language ${lang}`).toBeTruthy();
}

test.describe('controls stay in view on desktop', () => {
  for (const lang of LANGUAGES) {
    for (const width of WIDTHS) {
      test(`${lang} at ${width}px: no page scrolls sideways and every row action is visible`, async ({ page, request }) => {
        await seedWideRows(request);
        await setLanguage(request, lang);
        await page.setViewportSize({ width, height: 900 });
        try {
        for (const path of PAGES) {
          await page.goto(path);
          await page.waitForLoadState('networkidle');
          await expectNoHorizontalOverflow(page, `${path} (${lang}, ${width}px)`);

          const hidden = await page.evaluate((selector) => {
            const scroller = (el) => {
              for (let node = el.parentElement; node; node = node.parentElement) {
                const { overflowX } = getComputedStyle(node);
                if (['auto', 'scroll', 'hidden', 'clip'].includes(overflowX) && node.scrollWidth > node.clientWidth) return node;
              }
              return null;
            };
            const out = [];
            for (const el of document.querySelectorAll(selector)) {
              if (!el.checkVisibility({ visibilityProperty: true, opacityProperty: true })) continue;
              const box = el.getBoundingClientRect();
              const area = scroller(el)?.getBoundingClientRect() ?? { left: 0, right: document.documentElement.clientWidth };
              if (box.left < area.left - 1 || box.right > area.right + 1) {
                out.push(`${el.getAttribute('title') || el.textContent.trim() || el.outerHTML.slice(0, 80)} at ${Math.round(box.left)}-${Math.round(box.right)}px, visible area ${Math.round(area.left)}-${Math.round(area.right)}px`);
              }
            }
            return out;
          }, ACTIONS);
          expect(hidden, `${path} (${lang}, ${width}px): actions outside the visible area`).toEqual([]);
        }
        } finally {
          await setLanguage(request, 'en');
        }
      });
    }
  }
});
