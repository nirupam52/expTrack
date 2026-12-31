import { expect, test, type Page } from '@playwright/test';

const categories = [{ id: 1, name: 'Groceries' }, { id: 2, name: 'Transport' }];
const session = { email: 'test@example.com', defaultCurrency: 'USD', createdAt: '2026-01-15T10:30:00Z' };
const dashboard = {
	month: '2026-08',
	currencies: [{ currency: 'USD', fractionDigits: 2, totalMinor: '4250', categories: [{ categoryId: 1, amountMinor: '3000' }, { categoryId: 2, amountMinor: '1250' }] }],
	recentExpenses: [{ id: 1, title: 'Market', amountMinor: '3000', categoryId: 1, date: '2026-08-10', currency: 'USD', fractionDigits: 2, note: null }]
};

async function mockLedger(page: Page) {
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: session }));
	await page.route('**/api/categories', (route) => route.fulfill({ json: categories }));
}

test('loads the dashboard', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));

	await page.goto('/');

	await expect(page.getByRole('heading', { name: 'August 2026' })).toBeVisible();
	await expect(page.getByText('$42.50')).toBeVisible();
	await expect(page.getByRole('button', { name: 'View Groceries expenses for August 2026 in USD' })).toContainText('$30.00');
	const recent = page.getByRole('region', { name: 'Latest expenses' });
	await expect(recent.getByText('Market')).toBeVisible();
	await expect(recent.getByText('$30.00')).toBeVisible();
});

test('uses a fixed mobile dock and a wide desktop header navigation', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));

	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/');

	const navigation = page.getByRole('navigation', { name: 'Main navigation' });
	await expect(navigation).toHaveCSS('position', 'fixed');
	const add = navigation.getByRole('button', { name: 'Add expense', exact: true });
	await expect(add).toContainText('Add expense');
	const addBox = await add.boundingBox();
	expect(addBox!.width).toBeGreaterThanOrEqual(44);
	expect(addBox!.height).toBeGreaterThanOrEqual(44);
	const expense = page.locator('.recent-expenses li');
	await expect(expense).toBeVisible();
	await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
	const [navigationBox, expenseBox] = await Promise.all([navigation.boundingBox(), expense.boundingBox()]);
	expect(navigationBox).not.toBeNull();
	expect(expenseBox).not.toBeNull();
	expect(expenseBox!.y + expenseBox!.height).toBeLessThanOrEqual(navigationBox!.y);

	await page.setViewportSize({ width: 1440, height: 900 });
	const [desktopNavigationBox, headerBox] = await Promise.all([navigation.boundingBox(), page.locator('header').boundingBox()]);
	expect(desktopNavigationBox).not.toBeNull();
	expect(headerBox).not.toBeNull();
	expect(desktopNavigationBox!.y).toBeGreaterThanOrEqual(headerBox!.y);
	expect(desktopNavigationBox!.y + desktopNavigationBox!.height).toBeLessThanOrEqual(headerBox!.y + headerBox!.height);
	expect(await page.locator('.app').evaluate((element) => element.getBoundingClientRect().width)).toBeGreaterThan(672);
});

test('uses dark native controls and full-size text actions', async ({ page }) => {
	await page.emulateMedia({ colorScheme: 'dark' });
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => route.fulfill({ json: { items: dashboard.recentExpenses, nextCursor: null } }));

	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();
	await expect(page.getByRole('heading', { name: 'Expense history' })).toBeVisible();
	await page.getByRole('button', { name: 'Delete', exact: true }).click();

	await expect(page.locator('body')).toHaveCSS('background-color', 'rgb(16, 25, 22)');
	const sizes = await page.locator('button, input, select').evaluateAll((elements) => elements.map((element) => element.getBoundingClientRect()));
	expect(sizes.every((box) => box.width >= 44 && box.height >= 44)).toBe(true);
});

test('prioritises adding an expense in the desktop overview', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));

	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/');

	const addExpense = page.getByRole('button', { name: 'Add expense from dashboard' });
	await expect(addExpense).toBeVisible();
	const [summaryBox, recentBox] = await Promise.all([
		page.getByRole('region', { name: 'Total spending in USD' }).boundingBox(),
		page.getByRole('region', { name: 'Latest expenses' }).boundingBox()
	]);
	expect(summaryBox).not.toBeNull();
	expect(recentBox).not.toBeNull();
	expect(recentBox!.x).toBeGreaterThan(summaryBox!.x);
	expect(recentBox!.y).toBeLessThanOrEqual(summaryBox!.y + 1);

	await addExpense.click();
	await expect(page.getByRole('heading', { name: 'Add an expense' })).toBeVisible();
});

test('shows a dashboard error and retries', async ({ page }) => {
	let requests = 0;
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => {
		requests += 1;
		return requests === 1 ? route.fulfill({ status: 500, json: { detail: 'Unavailable' } }) : route.fulfill({ json: dashboard });
	});

	await page.goto('/');
	await expect(page.getByRole('alert')).toHaveText('Could not load your dashboard. Please try again.');
	await page.getByRole('button', { name: 'Retry' }).click();
	await expect(page.getByRole('heading', { name: 'August 2026' })).toBeVisible();
	expect(requests).toBe(2);
});

test('opens filtered history from a dashboard category with currency prefill', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route('**/api/expenses?**', (route) => {
		const url = new URL(route.request().url());
		expect(url.searchParams.get('categoryId')).toBe('1');
		expect(url.searchParams.get('currency')).toBe('USD');
		expect(url.searchParams.get('from')).toBe('2026-08-01');
		expect(url.searchParams.get('to')).toBe('2026-08-31');
		return route.fulfill({ json: { items: [dashboard.recentExpenses[0]], nextCursor: null } });
	});

	await page.goto('/');
	await page.getByRole('button', { name: 'View Groceries expenses for August 2026 in USD' }).click();

	await expect(page.getByRole('heading', { name: 'Expense history' })).toBeVisible();
	await expect(page.getByRole('combobox', { name: 'Category' })).toHaveValue('1');
	await expect(page.getByRole('textbox', { name: 'Currency' })).toHaveValue('USD');
	await expect(page.getByText('USD - 1 shown')).toBeVisible();
	await expect(page.getByRole('textbox', { name: 'From' })).toHaveValue('2026-08-01');
	await expect(page.getByRole('textbox', { name: 'To' })).toHaveValue('2026-08-31');
});

test('normalises and clears history currency filters', async ({ page }) => {
	await mockLedger(page);
	const historyCurrencies: Array<string | null> = [];
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => {
		const url = new URL(route.request().url());
		historyCurrencies.push(url.searchParams.get('currency'));
		return route.fulfill({ json: { items: dashboard.recentExpenses, nextCursor: null } });
	});
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));

	await page.setViewportSize({ width: 560, height: 844 });
	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();

	const category = page.getByRole('combobox', { name: 'Category' });
	const currency = page.getByRole('textbox', { name: 'Currency' });
	const from = page.getByRole('textbox', { name: 'From' });
	const to = page.getByRole('textbox', { name: 'To' });
	const [categoryBox, currencyBox, fromBox, toBox] = await Promise.all([category.boundingBox(), currency.boundingBox(), from.boundingBox(), to.boundingBox()]);
	expect(categoryBox).not.toBeNull();
	expect(currencyBox).not.toBeNull();
	expect(fromBox).not.toBeNull();
	expect(toBox).not.toBeNull();
	expect(categoryBox!.y).toBe(currencyBox!.y);
	expect(fromBox!.y).toBe(toBox!.y);
	expect(fromBox!.y).toBeGreaterThan(categoryBox!.y);

	await currency.fill(' usd ');
	await page.getByRole('button', { name: 'Apply filters' }).click();
	await expect.poll(() => historyCurrencies).toEqual([null, 'USD']);
	await expect(currency).toHaveValue('USD');

	await page.getByRole('button', { name: 'Clear filters' }).click();
	await expect.poll(() => historyCurrencies).toEqual([null, 'USD', null]);
	await expect(currency).toHaveValue('');
});

test('keeps applied history filters after editing an expense', async ({ page }) => {
	await mockLedger(page);
	const historyQueries: Array<[string | null, string | null]> = [];
	const market = dashboard.recentExpenses[0];
	const older = { ...market, id: 2, title: 'Older market', date: '2026-08-09' };
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => {
		const params = new URL(route.request().url()).searchParams;
		const query = params.get('query');
		const cursor = params.get('cursor');
		historyQueries.push([query, cursor]);
		return route.fulfill({ json: cursor
			? { items: [older], nextCursor: null }
			: { items: [market], nextCursor: query ? 'older-page' : null } });
	});
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route('**/api/expenses/1', (route) => route.fulfill({ json: market }));

	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();
	const search = page.getByRole('textbox', { name: 'Search title or note' });
	const loadMore = page.getByRole('button', { name: 'Load more' });
	const marketRow = page.getByRole('listitem').filter({ has: page.getByText('Market', { exact: true }) });
	await search.fill('Market');
	await page.getByRole('button', { name: 'Apply filters' }).click();

	for (const action of ['Cancel', 'Save changes']) {
		await search.fill('unapplied draft');
		await loadMore.click();
		await expect(page.getByText('Older market')).toBeVisible();
		await expect(marketRow).toBeVisible();
		await expect(loadMore).toBeHidden();
		await marketRow.getByRole('button', { name: 'Edit' }).click();
		await page.getByRole('button', { name: action, exact: true }).click();

		await expect(search).toHaveValue('Market');
		await expect(marketRow).toBeVisible();
		await expect(page.getByText('Older market')).toBeHidden();
		await expect(loadMore).toBeVisible();
	}

	expect(historyQueries).toEqual([
		[null, null], ['Market', null],
		['Market', 'older-page'], ['Market', null],
		['Market', 'older-page'], ['Market', null]
	]);
});

test('reopens History with blank filters and no old rows while page one loads', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	const { promise: held, resolve: release } = Promise.withResolvers<void>();
	const historyURL = /\/api\/expenses(?:\?.*)?$/;
	let hold = false;
	await page.route(historyURL, async (route) => {
		if (hold) await held;
		return route.fulfill({ json: { items: dashboard.recentExpenses, nextCursor: null } });
	});

	await page.goto('/');
	const history = page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' });
	const search = page.getByRole('textbox', { name: 'Search title or note' });
	await history.click();
	await search.fill('Market');
	await page.getByRole('button', { name: 'Apply filters' }).click();
	await expect(page.getByRole('button', { name: 'Apply filters' })).toBeEnabled();
	await expect(page.getByText('Market', { exact: true })).toBeVisible();
	await search.fill('unapplied draft');

	hold = true;
	try {
		const [reopened] = await Promise.all([page.waitForRequest(historyURL), history.click()]);
		expect(new URL(reopened.url()).search).toBe('');
		await expect(search).toHaveValue('');
		await expect(page.getByText('Loading expenses…')).toBeVisible();
		await expect(page.getByText('Market', { exact: true })).toBeHidden();
	} finally {
		release();
	}
	await expect(page.getByText('Market', { exact: true })).toBeVisible();
});

test('keeps the expense and confirmation open when deletion fails', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route('**/api/expenses', (route) => route.fulfill({ json: { items: dashboard.recentExpenses, nextCursor: null } }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	await page.route('**/api/expenses/1', (route) => route.fulfill({ status: 500 }));

	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByRole('button', { name: 'Delete expense' }).click();

	await expect(page.getByRole('alert')).toHaveText('Could not delete the expense. Please try again.');
	await expect(dialog).toBeVisible();
	await expect(dialog.getByRole('button', { name: 'Delete expense' })).toBeEnabled();
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(page.getByText('Market', { exact: true })).toBeVisible();
});

test('ignores the previous page one when History reopens before it arrives', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	const { promise: held, resolve: release } = Promise.withResolvers<void>();
	const historyURL = /\/api\/expenses(?:\?.*)?$/;
	const fresh = { ...dashboard.recentExpenses[0], id: 2, title: 'Fresh history expense' };
	await page.route(historyURL, async (route) => {
		const params = new URL(route.request().url()).searchParams;
		if (params.has('categoryId')) {
			await held;
			return route.fulfill({ json: { items: dashboard.recentExpenses, nextCursor: 'older-page' } });
		}
		return route.fulfill({ json: { items: [fresh], nextCursor: null } });
	});

	await page.goto('/');
	const drillDown = page.getByRole('button', { name: 'View Groceries expenses for August 2026 in USD' });
	const history = page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' });
	try {
		const [previous] = await Promise.all([page.waitForRequest(historyURL), drillDown.click()]);
		expect(new URL(previous.url()).searchParams.get('categoryId')).toBe('1');
		const [current] = await Promise.all([page.waitForRequest(historyURL), history.click()]);
		expect(new URL(current.url()).search).toBe('');
		await expect(page.getByText(fresh.title)).toBeVisible();

		const oldResponse = page.waitForResponse((response) => response.request() === previous);
		release();
		await (await oldResponse).finished();
		await expect(page.getByText(fresh.title)).toBeVisible();
		await expect(page.getByText('Market', { exact: true })).toBeHidden();
		await expect(page.getByRole('button', { name: 'Load more' })).toBeHidden();
	} finally {
		release();
	}
});

for (const exit of ['sign out', 'change password']) {
	test(`starts a fresh history after ${exit}`, async ({ page }) => {
		await mockLedger(page);
		let signedInAgain = false;
		const queries: Array<string | null> = [];
		await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
		await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => {
			queries.push(new URL(route.request().url()).searchParams.get('query'));
			const items = signedInAgain ? [{ ...dashboard.recentExpenses[0], id: 9, title: 'New session expense' }] : dashboard.recentExpenses;
			return route.fulfill({ json: { items, nextCursor: null } });
		});
		await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
		await page.route('**/api/auth/login', (route) => {
			signedInAgain = true;
			return route.fulfill({ status: 204 });
		});

		await page.goto('/');
		const history = page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' });
		const search = page.getByRole('textbox', { name: 'Search title or note' });
		const apply = page.getByRole('button', { name: 'Apply filters' });
		const profile = page.getByRole('button', { name: 'Profile' });
		await history.click();
		await search.fill('Market');
		await apply.click();
		await expect(apply).toBeEnabled();

		if (exit === 'sign out') {
			let attempts = 0;
			await page.route('**/api/auth/logout', (route) => route.fulfill({ status: ++attempts === 1 ? 500 : 204 }));
			const signOut = page.getByRole('menuitem', { name: 'Sign out' });
			await profile.click();
			await signOut.click();
			await expect(page.getByRole('alert')).toHaveText('Could not sign out. Please try again.');
			await expect(search).toHaveValue('Market');
			await expect(page.getByText('Market', { exact: true })).toBeVisible();
			await profile.click();
			await signOut.click();
		} else {
			await page.route('**/api/account/password', (route) => route.fulfill({ status: 204 }));
			await profile.click();
			await page.getByRole('menuitem', { name: 'Account settings' }).click();
			await page.getByRole('button', { name: 'Change password' }).click();
			await page.getByLabel('Current password').fill('old-password-1234');
			await page.getByLabel('New password', { exact: true }).fill('fresh-password-5678');
			await page.getByLabel('Confirm new password').fill('fresh-password-5678');
			await page.getByRole('button', { name: 'Change password' }).click();
		}

		await page.getByLabel('Email').fill(session.email);
		await page.getByLabel('Password', { exact: true }).fill('fresh-password-5678');
		await page.getByRole('button', { name: 'Sign in' }).click();
		await history.click();
		await expect(search).toHaveValue('');
		await expect(page.getByText('New session expense')).toBeVisible();
		await expect(page.getByText('Market', { exact: true })).toBeHidden();
		expect(queries).toEqual([null, 'Market', null]);
	});
}

for (const operation of ['create', 'edit'] as const) {
	test(`protects the expense draft and History during a pending ${operation}`, async ({ page }) => {
		await mockLedger(page);
		const expense = dashboard.recentExpenses[0];
		const saved = { ...expense, title: 'Saved expense' };
		const hold = Promise.withResolvers<void>();
		const dispatched = Promise.withResolvers<void>();
		let committed = false;
		let historyReads = 0;
		await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
		await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
		await page.route(/\/api\/expenses(?:\?.*)?$/, async (route) => {
			if (route.request().method() === 'POST') {
				dispatched.resolve();
				await hold.promise;
				committed = true;
				return route.fulfill({ status: 201, json: saved });
			}
			historyReads++;
			return route.fulfill({ json: { items: committed ? [saved] : [expense], nextCursor: null } });
		});
		await page.route('**/api/expenses/1', async (route) => {
			dispatched.resolve();
			await hold.promise;
			committed = true;
			return route.fulfill({ json: saved });
		});

		await page.goto('/');
		const nav = page.getByRole('navigation', { name: 'Main navigation' });
		const history = nav.getByRole('button', { name: 'History' });
		if (operation === 'edit') {
			await history.click();
			await page.getByRole('button', { name: 'Edit', exact: true }).click();
		} else {
			await nav.getByRole('button', { name: 'Add expense' }).click();
			await page.getByLabel('Amount').fill('30.00');
		}
		const title = page.getByLabel('What was it?');
		await title.fill(saved.title);
		await page.getByRole('button', { name: operation === 'create' ? 'Save expense' : 'Save changes' }).click();
		try {
			await dispatched.promise;
			await expect(title).toBeDisabled();
			await expect(history).toBeDisabled();
			await expect(page.getByRole('button', { name: 'Profile' })).toBeDisabled();
			if (operation === 'edit') await expect(page.getByRole('button', { name: 'Cancel' })).toBeDisabled();
			await page.getByRole('link', { name: 'ExpTrack' }).click();
			await expect(title).toHaveValue(saved.title);
			expect(historyReads).toBe(operation === 'create' ? 0 : 1);
		} finally {
			hold.resolve();
		}
		if (operation === 'create') await history.click();
		await expect(page.getByText(saved.title, { exact: true })).toBeVisible();
		expect(historyReads).toBe(operation === 'create' ? 1 : 2);
	});
}

test('warns of duplicates only when an attempted create is unconfirmed', async ({ page }) => {
	await mockLedger(page);
	let csrfFails = true;
	let posts = 0;
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route('**/api/auth/csrf', (route) => csrfFails
		? route.fulfill({ status: 500 })
		: route.fulfill({ json: { token: 'test-token' } }));
	await page.route('**/api/expenses', (route) => route.fulfill({ status: ++posts === 1 ? 400 : 500 }));

	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'Add expense' }).click();
	await page.getByLabel('What was it?').fill('Coffee');
	await page.getByLabel('Amount').fill('4.00');
	const save = page.getByRole('button', { name: 'Save expense' });
	const error = page.getByRole('alert');
	await save.click();
	await expect(error).toHaveText('Could not save the expense. Please try again.');
	expect(posts).toBe(0);
	csrfFails = false;
	await save.click();
	await expect(error).toHaveText('Enter a title, positive amount, category, and date.');
	await save.click();
	await expect(error).toContainText('Saving again can create a duplicate');
	await expect(page.getByLabel('What was it?')).toHaveValue('Coffee');
	expect(posts).toBe(2);
});

test('Account Back keeps History pages and unapplied search', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	const market = dashboard.recentExpenses[0];
	const older = { ...market, id: 2, title: 'Older market' };
	const reads: Array<string | null> = [];
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => {
		const cursor = new URL(route.request().url()).searchParams.get('cursor');
		reads.push(cursor);
		return route.fulfill({ json: { items: cursor ? [older] : [market], nextCursor: cursor ? null : 'older' } });
	});

	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();
	await page.getByRole('button', { name: 'Load more' }).click();
	await expect(page.getByText(older.title, { exact: true })).toBeVisible();
	const search = page.getByLabel('Search title or note');
	await search.fill('unapplied draft');
	await page.getByRole('button', { name: 'Profile' }).click();
	await page.getByRole('menuitem', { name: 'Account settings' }).click();
	await page.getByRole('button', { name: 'Back' }).click();

	await expect(search).toHaveValue('unapplied draft');
	await expect(page.getByText(market.title, { exact: true })).toBeVisible();
	await expect(page.getByText(older.title, { exact: true })).toBeVisible();
	expect(reads).toEqual([null, 'older']);
});

test('distinguishes no current-month spending from no expenses', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { ...dashboard, currencies: [] } }));

	await page.goto('/');

	await expect(page.getByRole('heading', { name: 'No spending this month yet.' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Start adding expenses to see insights here.' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Add an expense' })).toBeVisible();
	await expect(page.getByText('Market')).toBeVisible();
});
