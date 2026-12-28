// @ts-check
// Covers issue #185: optional price components for metered contracts.
const { test, expect } = require('./helpers/settings-server');
const {
  uniqueName, seed, gotoSubscriptions, form, openAddForm, openEditForm, submitAndWaitForReload, findSubscription,
} = require('./helpers/subscription-ui');

const rows = page => form(page).locator('#price-component-rows > div');
const field = (row, name) => row.locator(`[data-field="${name}"]`);
const addButton = page => form(page).locator('#add-price-component');

async function fillRow(row, { label, amount, unit, validFrom }) {
  await field(row, 'label').fill(label);
  await field(row, 'amount').fill(amount);
  await field(row, 'unit').fill(unit);
  if (validFrom) await field(row, 'valid_from').fill(validFrom);
}

test('price components are added, edited and removed in the form', async ({ page, request }) => {
  const name = uniqueName('Electricity');
  const { id } = await seed(request, { name, cost: '78', schedule: 'Monthly', status: 'Active' });
  try {
    await gotoSubscriptions(page);
    await openEditForm(page, name);
    await expect(rows(page)).toHaveCount(0);
    await addButton(page).click();
    await expect(field(rows(page).first(), 'label')).toBeFocused();
    await fillRow(rows(page).nth(0), { label: 'Base fee', amount: '101.28', unit: 'year' });
    await addButton(page).click();
    await fillRow(rows(page).nth(1), { label: 'Unit <b>price</b>', amount: '0.2430', unit: 'kWh', validFrom: '2027-01-01' });
    await addButton(page).click(); // left empty, so it is ignored
    await submitAndWaitForReload(page);

    let stored = await findSubscription(request, name);
    expect(stored.cost).toBe(78);
    expect(stored.price_components).toEqual([
      { label: 'Base fee', amount: 101.28, unit: 'year' },
      { label: 'Unit <b>price</b>', amount: 0.243, unit: 'kWh', valid_from: '2027-01-01' },
    ]);

    await openEditForm(page, name);
    await expect(rows(page)).toHaveCount(2);
    await expect(field(rows(page).nth(1), 'label')).toHaveValue('Unit <b>price</b>');
    await expect(field(rows(page).nth(1), 'amount')).toHaveValue('0.243');
    await expect(field(rows(page).nth(1), 'valid_from')).toHaveValue('2027-01-01');
    await rows(page).nth(0).locator('[data-remove]').click();
    await expect(addButton(page)).toBeFocused();
    await submitAndWaitForReload(page);
    stored = await findSubscription(request, name);
    expect(stored.price_components.map(c => c.unit)).toEqual(['kWh']);
  } finally {
    await request.delete(`/api/subscriptions/${id}`);
  }
});

test('an incomplete price component is refused before the form is sent', async ({ page, request }) => {
  const name = uniqueName('Incomplete');
  const { id } = await seed(request, { name, cost: '5', schedule: 'Monthly', status: 'Active' });
  try {
    await gotoSubscriptions(page);
    await openEditForm(page, name);
    await addButton(page).click();
    await field(rows(page).first(), 'label').fill('Unit price');
    await form(page).locator('button[type="submit"]').click();
    await expect(field(rows(page).first(), 'amount')).toBeFocused();
    await expect(form(page)).toBeVisible();
    expect((await findSubscription(request, name)).price_components).toEqual([]);
  } finally {
    await request.delete(`/api/subscriptions/${id}`);
  }
});

test('unsaved price components do not carry over to the next form', async ({ page, request }) => {
  const first = uniqueName('First');
  const second = uniqueName('Second');
  const ids = [];
  try {
    for (const name of [first, second]) {
      ids.push((await seed(request, {
        name, cost: '5', schedule: 'Monthly', status: 'Active',
        price_components: JSON.stringify([{ label: `Price of ${name}`, amount: 1, unit: 'kWh' }]),
      })).id);
    }
    await gotoSubscriptions(page);
    await openEditForm(page, first);
    await addButton(page).click();
    await fillRow(rows(page).nth(1), { label: 'Unsaved', amount: '9', unit: 'year' });
    await page.keyboard.press('Escape');
    if (await page.locator('#modal').isVisible()) await page.locator('#modal-content button').first().click();

    await openEditForm(page, second);
    await expect(rows(page)).toHaveCount(1);
    await expect(field(rows(page).first(), 'label')).toHaveValue(`Price of ${second}`);
    await page.locator('#modal-content button').first().click();

    await openAddForm(page);
    await expect(rows(page)).toHaveCount(0);
  } finally {
    await Promise.all(ids.map(id => request.delete(`/api/subscriptions/${id}`)));
  }
});
