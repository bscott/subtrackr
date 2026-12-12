// @ts-check
// Covers issue #170 (customer and contract number) and issue #171 (minimum
// term end feeding the cancel-by date).
//
// Runs against a private server (settings-server), so the date format and
// language are the defaults whatever other specs change.
const { test, expect } = require('./helpers/settings-server');
const { row, gotoSubscriptions, openEditForm, form, findSubscription } = require('./helpers/subscription-ui');

function formatDateInput(date) {
  return date.toISOString().slice(0, 10);
}

// The default display format of a fresh server, MM/DD/YYYY.
function displayDate(date) {
  const [y, m, d] = formatDateInput(date).split('-');
  return `${m}/${d}/${y}`;
}

function addDays(date, days) {
  const result = new Date(date);
  result.setUTCDate(result.getUTCDate() + days);
  return result;
}

async function firstCategoryID(request) {
  const response = await request.get('/api/categories');
  expect(response.ok()).toBeTruthy();
  let categories = await response.json();
  if (categories.length === 0) {
    const created = await request.post('/api/categories', { data: { name: `Contract Test ${Date.now()}` } });
    expect(created.ok()).toBeTruthy();
    categories = [await created.json()];
  }
  return String(categories[0].id);
}

test('customer and contract numbers are entered in the form, shown in the list and searchable', async ({ page, request }) => {
  const suffix = Date.now();
  const name = `Insurance ${suffix}`;
  const other = `Unrelated ${suffix}`;
  const contract = `POL-${suffix}`;
  const categoryID = await firstCategoryID(request);
  const createdIDs = [];

  try {
    const otherResponse = await request.post('/api/subscriptions', {
      form: { name: other, cost: '5', schedule: 'Monthly', status: 'Active', category_id: categoryID },
    });
    expect(otherResponse.ok()).toBeTruthy();
    createdIDs.push((await otherResponse.json()).id);

    const created = await request.post('/api/subscriptions', {
      form: { name, cost: '12', schedule: 'Monthly', status: 'Active', category_id: categoryID },
    });
    expect(created.ok()).toBeTruthy();
    const subscription = await created.json();
    createdIDs.push(subscription.id);
    expect(subscription.customer_number).toBe('');
    expect(subscription.contract_number).toBe('');

    await page.goto('/subscriptions');
    await page.waitForLoadState('networkidle');
    const row = page.locator('tbody tr', { hasText: name });
    await expect(row.locator('[data-reference-numbers]')).toHaveCount(0);

    await row.locator('button[hx-get^="/form/subscription/"]').click();
    await expect(page.locator('#customer_number')).toBeVisible();
    await page.locator('#customer_number').fill('CUST-42');
    await page.locator('#contract_number').fill(contract);
    const refresh = page.waitForEvent('load');
    await page.locator('#modal-content form button[type="submit"]').click();
    await refresh;

    const stored = await (await request.get(`/api/subscriptions/${subscription.id}`)).json();
    expect(stored.customer_number).toBe('CUST-42');
    expect(stored.contract_number).toBe(contract);

    await page.waitForLoadState('networkidle');
    const numbers = page.locator('tbody tr', { hasText: name }).locator('[data-reference-numbers]');
    await expect(numbers).toContainText('CUST-42');
    await expect(numbers).toContainText(contract);

    // Searching by the contract number finds the subscription and hides others.
    await page.locator('#subscription-search').fill(contract.toLowerCase());
    await expect(page.locator('tbody tr', { hasText: name })).toBeVisible();
    await expect(page.locator('tbody tr', { hasText: other })).toBeHidden();
  } finally {
    await Promise.all(createdIDs.map(id => request.delete(`/api/subscriptions/${id}`)));
  }
});

test('a minimum term end moves the cancel-by date to the end of the term', async ({ page, request }) => {
  const suffix = Date.now();
  const name = `Mobile Plan ${suffix}`;
  const categoryID = await firstCategoryID(request);
  const today = new Date(`${formatDateInput(new Date())}T00:00:00Z`);
  const renewal = addDays(today, 20);
  const termEnd = addDays(today, 400);
  const createdIDs = [];

  try {
    const response = await request.post('/api/subscriptions', {
      form: {
        name, cost: '20', schedule: 'Monthly', status: 'Active', category_id: categoryID,
        renewal_date: formatDateInput(renewal), cancellation_notice_days: '30',
      },
    });
    expect(response.ok()).toBeTruthy();
    const created = await response.json();
    createdIDs.push(created.id);

    // Without a term the deadline follows the next renewal.
    const renewalCancelBy = formatDateInput(addDays(renewal, -30));
    const termCancelBy = formatDateInput(addDays(termEnd, -30));
    const icalCancelBy = async () => {
      const ical = await (await request.get('/api/export/ical')).text();
      const event = ical.split('BEGIN:VEVENT').find(block => block.includes(`subtrackr-cancelby-${created.id}-`));
      expect(event).toBeDefined();
      return /DTSTART;VALUE=DATE:(\d{8})/.exec(event || '')?.[1];
    };
    expect(await icalCancelBy()).toBe(renewalCancelBy.replaceAll('-', ''));

    await page.goto('/subscriptions');
    await page.waitForLoadState('networkidle');
    const row = page.locator('tbody tr', { hasText: name });
    await expect(row.locator('[data-minimum-term]')).toHaveCount(0);

    await row.locator('button[hx-get^="/form/subscription/"]').click();
    const termInput = page.locator('#minimum_term_end');
    await expect(termInput).toBeVisible();
    await expect(termInput).toHaveValue('');
    await termInput.fill(formatDateInput(termEnd));
    const refresh = page.waitForEvent('load');
    await page.locator('#modal-content form button[type="submit"]').click();
    await refresh;

    const stored = await (await request.get(`/api/subscriptions/${created.id}`)).json();
    expect(stored.minimum_term_end.slice(0, 10)).toBe(formatDateInput(termEnd));
    expect(await icalCancelBy()).toBe(termCancelBy.replaceAll('-', ''));

    await page.waitForLoadState('networkidle');
    const updatedRow = page.locator('tbody tr', { hasText: name });
    await expect(updatedRow.locator('[data-minimum-term]')).toBeVisible();
    await expect(updatedRow.locator('[data-cancel-by]')).toBeVisible();

    // A term end on or before the start date is refused in the open form.
    const rejected = await request.put(`/api/subscriptions/${created.id}`, {
      form: { start_date: formatDateInput(addDays(termEnd, 1)) },
    });
    expect(rejected.status()).toBe(400);

    // Clearing the term brings back the renewal-based deadline.
    const cleared = await request.put(`/api/subscriptions/${created.id}`, { form: { minimum_term_end: '' } });
    expect(cleared.ok()).toBeTruthy();
    expect(await icalCancelBy()).toBe(renewalCancelBy.replaceAll('-', ''));
  } finally {
    await Promise.all(createdIDs.map(id => request.delete(`/api/subscriptions/${id}`)));
  }
});

test('the edit form explains a deadline that comes from the minimum term', async ({ page, request }) => {
  const name = `Term Deadline ${Date.now()}`;
  const today = new Date(`${formatDateInput(new Date())}T00:00:00Z`);
  const termEnd = addDays(today, 400);
  const response = await request.post('/api/subscriptions', {
    form: {
      name, cost: '20', schedule: 'Monthly', status: 'Active', category_id: await firstCategoryID(request),
      renewal_date: formatDateInput(addDays(today, 20)), minimum_term_end: formatDateInput(termEnd),
      cancellation_notice_days: '30', to_cancel: 'true', to_cancel_reminder_days: '5',
    },
  });
  expect(response.ok()).toBeTruthy();
  const created = await response.json();

  try {
    await gotoSubscriptions(page);
    await openEditForm(page, name);
    let deadline = form(page).locator('[data-to-cancel-deadline]');
    await expect(deadline).toContainText(`Cancel by ${displayDate(addDays(termEnd, -30))}.`);
    await expect(deadline).toContainText(
      `That is 30 days before the minimum term ends on ${displayDate(termEnd)}, because of the notice period.`);

    // Without a notice period the last day to cancel is the end of the term,
    // not the next monthly renewal.
    expect((await request.put(`/api/subscriptions/${created.id}`, { form: { cancellation_notice_days: '0' } })).ok()).toBeTruthy();
    await gotoSubscriptions(page);
    await openEditForm(page, name);
    deadline = form(page).locator('[data-to-cancel-deadline]');
    await expect(deadline).toContainText(`Cancel by ${displayDate(termEnd)}.`);
    await expect(deadline).toContainText('No notice period is set, so the last day to cancel is the end of the minimum term.');
  } finally {
    await request.delete(`/api/subscriptions/${created.id}`);
  }
});

test('the list shows the minimum term only while the subscription is active or on trial', async ({ page, request }) => {
  const name = `Term Status ${Date.now()}`;
  const today = new Date(`${formatDateInput(new Date())}T00:00:00Z`);
  const response = await request.post('/api/subscriptions', {
    form: {
      name, cost: '20', schedule: 'Monthly', status: 'Trial', category_id: await firstCategoryID(request),
      renewal_date: formatDateInput(addDays(today, 20)), minimum_term_end: formatDateInput(addDays(today, 400)),
    },
  });
  expect(response.ok()).toBeTruthy();
  const created = await response.json();

  try {
    await gotoSubscriptions(page);
    await expect(row(page, name).locator('[data-minimum-term]')).toBeVisible();

    for (const status of ['Paused', 'Cancelled']) {
      expect((await request.put(`/api/subscriptions/${created.id}`, { form: { status } })).ok()).toBeTruthy();
      await gotoSubscriptions(page);
      await expect(row(page, name)).toBeVisible();
      await expect(row(page, name).locator('[data-minimum-term]'), status).toHaveCount(0);
    }
  } finally {
    await request.delete(`/api/subscriptions/${created.id}`);
  }
});

test('the duplicate button keeps the customer number and the term but not the contract number', async ({ page, request }) => {
  const name = `Dup Contract ${Date.now()}`;
  const termEnd = formatDateInput(addDays(new Date(), 400));
  const response = await request.post('/api/subscriptions', {
    form: {
      name, cost: '9', schedule: 'Monthly', status: 'Active', category_id: await firstCategoryID(request),
      customer_number: 'CUST-7', contract_number: 'CON-7', minimum_term_end: termEnd,
    },
  });
  expect(response.ok()).toBeTruthy();
  const created = await response.json();
  let copy;

  try {
    await gotoSubscriptions(page);
    page.once('dialog', dialog => dialog.accept());
    await row(page, name).locator('button[title="Duplicate"]').click();
    await expect.poll(async () => (copy = await findSubscription(request, `${name} (Copy)`)) !== undefined).toBe(true);

    expect(copy.customer_number).toBe('CUST-7');
    expect(copy.contract_number).toBe('');
    expect(copy.minimum_term_end.slice(0, 10)).toBe(termEnd);
  } finally {
    await request.delete(`/api/subscriptions/${created.id}`);
    if (copy) await request.delete(`/api/subscriptions/${copy.id}`);
  }
});

test('the customer number is searchable and markup in it is shown as text', async ({ page, request }) => {
  const suffix = Date.now();
  const name = `Escaped Ref ${suffix}`;
  const customer = `<b>K-${suffix}</b>`;
  const response = await request.post('/api/subscriptions', {
    form: { name, cost: '3', schedule: 'Monthly', status: 'Active', category_id: await firstCategoryID(request), customer_number: customer },
  });
  expect(response.ok()).toBeTruthy();
  const created = await response.json();

  try {
    await gotoSubscriptions(page);
    const numbers = row(page, name).locator('[data-reference-numbers]');
    await expect(numbers).toContainText(customer);
    await expect(numbers.locator('b')).toHaveCount(0);

    await page.locator('#subscription-search').fill(`k-${suffix}`);
    await expect(row(page, name)).toBeVisible();
    await page.locator('#subscription-search').fill(`nothing-${suffix}`);
    await expect(row(page, name)).toBeHidden();
  } finally {
    await request.delete(`/api/subscriptions/${created.id}`);
  }
});

test('the cancel-by explanation follows edits before they are saved', async ({ page, request }) => {
  const name = `Live Preview ${Date.now()}`;
  const today = new Date(`${formatDateInput(new Date())}T00:00:00Z`);
  const renewal = addDays(today, 40);
  const termEnd = addDays(today, 400);
  const response = await request.post('/api/subscriptions', {
    form: {
      name, cost: '20', schedule: 'Monthly', status: 'Active', category_id: await firstCategoryID(request),
      renewal_date: formatDateInput(renewal), cancellation_notice_days: '10', to_cancel: 'true', to_cancel_reminder_days: '5',
    },
  });
  expect(response.ok()).toBeTruthy();
  const created = await response.json();

  try {
    await gotoSubscriptions(page);
    await openEditForm(page, name);
    const deadline = form(page).locator('[data-to-cancel-deadline]');
    await expect(deadline).toContainText(`Cancel by ${displayDate(addDays(renewal, -10))}.`);

    await form(page).locator('#cancellation_notice_days').fill('20');
    await expect(deadline).toContainText(`Cancel by ${displayDate(addDays(renewal, -20))}.`);
    await expect(deadline).toContainText('That is 20 days before the renewal');

    await form(page).locator('#minimum_term_end').fill(formatDateInput(termEnd));
    await expect(deadline).toContainText(`Cancel by ${displayDate(addDays(termEnd, -20))}.`);
    await expect(deadline).toContainText('minimum term ends on');

    // A notice period longer than the time left warns at once.
    await form(page).locator('#minimum_term_end').fill('');
    await form(page).locator('#cancellation_notice_days').fill('60');
    await expect(form(page).locator('[data-to-cancel-missed]')).toBeVisible();

    // Nothing is saved until the form is.
    const stored = await (await request.get(`/api/subscriptions/${created.id}`)).json();
    expect(stored.cancellation_notice_days).toBe(10);
    expect(stored.minimum_term_end).toBeNull();
  } finally {
    await request.delete(`/api/subscriptions/${created.id}`);
  }
});

test('the list shows a minimum term even when there is no renewal date', async ({ page, request }) => {
  const name = `Term No Renewal ${Date.now()}`;
  const termEnd = addDays(new Date(`${formatDateInput(new Date())}T00:00:00Z`), 200);
  // A trial gets no renewal date of its own.
  const response = await request.post('/api/subscriptions', {
    form: {
      name, cost: '0', schedule: 'Monthly', status: 'Trial', category_id: await firstCategoryID(request),
      minimum_term_end: formatDateInput(termEnd), cancellation_notice_days: '14',
    },
  });
  expect(response.ok()).toBeTruthy();
  const created = await response.json();

  try {
    expect(created.renewal_date).toBeNull();
    await gotoSubscriptions(page);
    await expect(row(page, name).locator('[data-minimum-term]')).toContainText(displayDate(termEnd));
    await expect(row(page, name).locator('[data-cancel-by]')).toContainText(displayDate(addDays(termEnd, -14)));
  } finally {
    await request.delete(`/api/subscriptions/${created.id}`);
  }
});
