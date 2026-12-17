// @ts-check
// The edit, duplicate and delete buttons stay in view when the subscription
// table is wider than its box (#176). The table scrolls sideways inside
// #subscription-list, whose scrollbar sits below the last row, so the actions
// column is sticky on the right and must carry an opaque background that
// follows the row in every theme, hovered or not.
const { test, expect } = require('@playwright/test');
const { uniqueName, seed, row, gotoSubscriptions } = require('./helpers/subscription-ui');

test.use({ viewport: { width: 1280, height: 800 } });

const THEMES = ['dark-classic', 'default', 'dark', 'midnight', 'ocean', 'christmas'];

async function seedWideRow(request) {
  // Cells don't wrap, so a long name, label and reference numbers widen the table.
  const name = `${uniqueName('Wide')} Streaming Premium Family Plan With Extras`;
  const sub = await seed(request, {
    name,
    cost: '12.99',
    label: 'Shared with the whole household and two neighbours',
    customer_number: 'CUST-0000-1111-2222-3333',
    contract_number: 'CONTRACT-4444-5555-6666-7777',
    notes: 'Check the family plan price before renewing',
  });
  return { name, sub };
}

/** Background of an element as painted: colour and any gradient. */
const paint = (locator) => locator.evaluate((el) => {
  const style = getComputedStyle(el);
  return { color: style.backgroundColor, image: style.backgroundImage };
});

const opaque = ({ color, image }) => image !== 'none' || /^rgb\(/.test(color) || /^rgba\(.*,\s*1\)$/.test(color);

test.describe('subscription list actions column', () => {
  test('every row keeps its buttons in view when the table is wider than the list', async ({ page, request }) => {
    const { name, sub } = await seedWideRow(request);
    try {
      await gotoSubscriptions(page);
      const list = page.locator('#subscription-list');
      const { scrollWidth, clientWidth } = await list.evaluate((el) => ({ scrollWidth: el.scrollWidth, clientWidth: el.clientWidth }));
      expect(scrollWidth, 'the seeded row makes the table overflow, as in the report').toBeGreaterThan(clientWidth);

      const box = await list.boundingBox();
      const edits = list.locator('tbody tr button[hx-get^="/form/subscription/"]');
      const count = await edits.count();
      expect(count).toBeGreaterThan(0);
      for (let i = 0; i < count; i++) {
        const edit = await edits.nth(i).boundingBox();
        expect(edit.x + edit.width, `row ${i + 1} edit button`).toBeLessThanOrEqual(box.x + box.width);
      }

      // The button is usable, not just painted: it opens the form.
      await row(page, name).locator(`button[hx-get="/form/subscription/${sub.id}"]`).click();
      await expect(page.locator('#modal-content input[name="name"]')).toHaveValue(name);
    } finally {
      await request.delete(`/api/subscriptions/${sub.id}`);
    }
  });

  test('the actions column is opaque and follows the row background in every theme', async ({ page, request }) => {
    const { name, sub } = await seedWideRow(request);
    try {
      for (const theme of THEMES) {
        await page.addInitScript((value) => localStorage.setItem('subtrackr-theme', value), theme);
        await gotoSubscriptions(page);
        const tr = row(page, name);
        const cell = tr.locator('td[data-actions-column]');
        const header = page.locator('th[data-actions-column]');
        await expect(header).not.toHaveText(/^\s*$/);

        for (const [what, el] of [['cell', cell], ['header', header]]) {
          expect(opaque(await paint(el)), `${theme}: ${what} background is opaque`).toBe(true);
        }
        expect(await paint(cell), `${theme}: cell matches its row`).toEqual(await paint(tr));

        // The row fades its hover colour in over 150 ms, and WebKit updates the
        // inherited cell colour a little after the row, so wait for them to settle.
        await tr.locator('td').first().hover();
        await expect
          .poll(async () => {
            const [rowPaint, cellPaint] = [await paint(tr), await paint(cell)];
            return JSON.stringify(rowPaint) === JSON.stringify(cellPaint) && opaque(cellPaint);
          }, { message: `${theme}: hovered cell is opaque and matches its row`, timeout: 3000 })
          .toBe(true);
      }
    } finally {
      await request.delete(`/api/subscriptions/${sub.id}`);
    }
  });
});
