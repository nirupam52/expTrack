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

	await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible();
	await expect(page.getByText('$42.50')).toBeVisible();
	const category = page.getByRole('button', { name: 'View Groceries expenses for August 2026 in USD' });
	await expect(category).toContainText('$30.00');
	expect((await category.locator('..').boundingBox())!.height).toBeLessThanOrEqual(46);
	const recent = page.getByRole('region', { name: 'Latest · all currencies & dates' });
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
	await expect(page.getByRole('heading', { name: 'History', exact: true })).toBeVisible();
	await page.getByRole('button', { name: /Market/ }).click();
	await page.getByRole('button', { name: 'Delete expense…', exact: true }).click();

	await expect(page.locator('body')).toHaveCSS('background-color', 'rgb(16, 25, 22)');
	const sizes = await page.locator('button:visible, input:visible, select:visible').evaluateAll((elements) => elements.map((element) => element.getBoundingClientRect()));
	expect(sizes.every((box) => box.width >= 44 && box.height >= 44)).toBe(true);
});

test('prioritises adding an expense in the desktop overview', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));

	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/');

	const addExpense = page.getByRole('navigation').getByRole('button', { name: 'Add expense', exact: true });
	await expect(addExpense).toBeVisible();
	const [summaryBox, recentBox] = await Promise.all([
		page.getByRole('region', { name: 'Total spending in USD' }).boundingBox(),
		page.getByRole('region', { name: 'Latest · all currencies & dates' }).boundingBox()
	]);
	expect(summaryBox).not.toBeNull();
	expect(recentBox).not.toBeNull();
	expect(recentBox!.x).toBe(summaryBox!.x);
	expect(recentBox!.y).toBeGreaterThanOrEqual(summaryBox!.y + summaryBox!.height);

	await addExpense.click();
	const sheet = page.getByRole('dialog', { name: 'New expense' });
	await expect(sheet).toBeVisible();
	await expect(sheet.getByLabel('Amount')).toBeFocused();
	await sheet.getByRole('button', { name: 'Close expense sheet' }).focus();
	await page.keyboard.press('Shift+Tab');
	await expect(sheet.getByRole('button', { name: 'Save + another' })).toBeFocused();
	await page.keyboard.press('Tab');
	await expect(sheet.getByRole('button', { name: 'Close expense sheet' })).toBeFocused();
	const drawer = await sheet.boundingBox();
	expect(drawer!.width).toBe(440);
	await page.keyboard.press('Escape');
	await expect(sheet).toBeHidden();
	await expect(addExpense).toBeFocused();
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
	await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible();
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
	await page.setViewportSize({ width: 390, height: 350 });
	const category = page.getByRole('button', { name: 'View Groceries expenses for August 2026 in USD' });
	const categoryTarget = await category.elementHandle();
	await categoryTarget!.evaluate((button) => {
		button.addEventListener('click', () => button.setAttribute('data-scroll-at-click', String(scrollY)), { capture: true, once: true });
	});
	await category.click();
	const scroll = Number(await categoryTarget!.getAttribute('data-scroll-at-click'));
	expect(scroll).toBeGreaterThan(0);

	await expect(page.getByRole('heading', { name: 'Groceries · August', exact: true })).toBeFocused();
	const filters = page.getByRole('group', { name: 'History filters' });
	await expect(filters.getByRole('button', { name: 'Groceries', exact: true })).toBeVisible();
	await expect(filters.getByRole('button', { name: 'USD', exact: true })).toBeVisible();
	await expect(filters.getByRole('button', { name: /Dates: Aug/ })).toContainText('2026');
	await expect(page.getByRole('button', { name: /Market/ })).toBeVisible();
	await page.getByRole('button', { name: 'Back to Overview', exact: true }).click();
	await expect(category).toBeFocused();
	expect(await page.evaluate(() => scrollY)).toBe(scroll);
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

	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();

	const filters = page.getByRole('group', { name: 'History filters' });
	const currencies = filters.getByRole('button', { name: 'All currencies' });
	await currencies.click();
	const picker = page.getByRole('dialog', { name: 'Currency' });
	await picker.getByRole('textbox', { name: 'Currency code' }).fill('usd');
	await picker.getByRole('button', { name: 'Apply currency' }).click();
	await expect.poll(() => historyCurrencies).toEqual([null, 'USD']);
	await expect(filters.getByRole('button', { name: 'USD', exact: true })).toBeVisible();
	expect(await filters.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);

	await filters.getByRole('button', { name: 'Clear currency filter' }).click();
	await expect.poll(() => historyCurrencies).toEqual([null, 'USD', null]);
	await expect(currencies).toBeFocused();
});

test('keeps pages and focus on cancel, and restores the edit anchor on save', async ({ page }) => {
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
	const search = page.getByRole('searchbox', { name: 'Search title or note' });
	const loadMore = page.getByRole('button', { name: 'Load more' });
	const marketRow = page.getByRole('listitem').filter({ has: page.getByText('Market', { exact: true }) });
	await search.fill('Market');
	await page.getByRole('button', { name: 'Search', exact: true }).click();

	await search.fill('unapplied draft');
	await loadMore.click();
	await expect(page.getByText('Older market')).toBeVisible();
	const trigger = marketRow.getByRole('button', { name: /Market/ });
	await trigger.click();
	const position = await page.evaluate(() => scrollY);
	await page.getByRole('button', { name: 'Close expense sheet' }).click();
	await expect(search).toHaveValue('unapplied draft');
	await expect(page.getByText('Older market')).toBeVisible();
	await expect(trigger).toBeFocused();
	expect(await page.evaluate(() => scrollY)).toBe(position);
	expect(historyQueries).toEqual([[null, null], ['Market', null], ['Market', 'older-page']]);

	await trigger.click();
	await page.getByRole('button', { name: 'Save changes', exact: true }).click();
	await expect(search).toHaveValue('Market');
	await expect(page.getByText('Older market')).toBeVisible();
	await expect(trigger).toBeFocused();
	await expect(loadMore).toBeHidden();

	await expect.poll(() => historyQueries).toEqual([
		[null, null], ['Market', null],
		['Market', 'older-page'], ['Market', null], ['Market', 'older-page']
	]);
});

test('moves focus to History when an edited expense no longer matches', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	let edited = false;
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => route.fulfill({ json: { items: edited ? [] : dashboard.recentExpenses, nextCursor: null } }));
	await page.route('**/api/expenses/1', (route) => {
		edited = true;
		return route.fulfill({ json: { ...dashboard.recentExpenses[0], categoryId: 2 } });
	});
	await page.goto('/');
	await page.getByRole('navigation').getByRole('button', { name: 'History' }).click();
	await page.getByRole('button', { name: 'All categories' }).click();
	await page.getByRole('dialog', { name: 'Category' }).getByRole('button', { name: 'Groceries' }).click();
	await page.getByRole('button', { name: /Market/ }).click();
	const sheet = page.getByRole('dialog', { name: 'Edit expense' });
	await sheet.getByRole('button', { name: 'Transport' }).click();
	await sheet.getByRole('button', { name: 'Save changes' }).click();
	await expect(page.getByRole('heading', { name: 'History', exact: true })).toBeFocused();
	await expect(page.getByText('No expenses match these filters.')).toBeVisible();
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
	const search = page.getByRole('searchbox', { name: 'Search title or note' });
	await history.click();
	await search.fill('Market');
	await page.getByRole('button', { name: 'Search', exact: true }).click();
	await expect(page.getByRole('button', { name: 'Search', exact: true })).toBeEnabled();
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

for (const result of [204, 404, 'cancel', 'csrf-404', 'unexpected-200'] as const) {
	test(`uses only the target DELETE to confirm removal: ${result}`, async ({ page }) => {
		await mockLedger(page);
		let overviewReads = 0;
		let historyReads = 0;
		let deletes = 0;
		let removed = false;
		const release = Promise.withResolvers<void>();
		await page.route('**/api/expenses/dashboard', (route) => {
			overviewReads++;
			const json = removed ? { ...dashboard, currencies: [], recentExpenses: [] } : dashboard;
			return route.fulfill({ json });
		});
		await page.route('**/api/auth/csrf', (route) => result === 'csrf-404'
			? route.fulfill({ status: 404 })
			: route.fulfill({ json: { token: 'test-token' } }));
		await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => {
			historyReads++;
			return route.fulfill({ json: { items: removed ? [] : dashboard.recentExpenses, nextCursor: null } });
		});
		await page.route('**/api/expenses/1', async (route) => {
			expect(route.request().method()).toBe('DELETE');
			if (++deletes === 1) {
				await release.promise;
				if (result === 'cancel') removed = true;
				return route.fulfill({ status: result === 'unexpected-200' ? 200 : 500 });
			}
			removed = true;
			return route.fulfill({ status: typeof result === 'number' ? result : 204 });
		});

		await page.goto('/');
		await page.getByRole('button', { name: 'View Groceries expenses for August 2026 in USD' }).click();
		await page.getByRole('button', { name: /Market/ }).click();
		await page.getByRole('button', { name: 'Delete expense…', exact: true }).click();
		const dialog = page.getByRole('alertdialog');
		const cancel = dialog.getByRole('button', { name: 'Cancel' });
		const remove = dialog.getByRole('button', { name: 'Delete expense', exact: true });
		await expect(cancel).toBeFocused();
		await page.keyboard.press('Shift+Tab');
		await expect(remove).toBeFocused();
		await page.keyboard.press('Tab');
		await expect(cancel).toBeFocused();
		try {
			await remove.click();
			if (result !== 'csrf-404') {
				await expect(dialog.getByRole('button', { name: 'Deleting…' })).toBeDisabled();
				await page.keyboard.press('Escape');
				await expect(dialog).toBeVisible();
			}
		} finally {
			release.resolve();
		}
		if (result === 'csrf-404') {
			await expect(dialog.getByRole('alert')).toContainText('Could not delete the expense.');
			expect(deletes).toBe(0);
			await cancel.click();
			await expect(page.getByRole('button', { name: 'Delete expense…' })).toBeFocused();
			expect(historyReads).toBe(1);
			return;
		}
		await expect(dialog.getByRole('alert')).toContainText("Couldn't confirm deletion.");
		expect(historyReads).toBe(1);
		expect(overviewReads).toBe(1);
		if (typeof result === 'number') {
			await dialog.getByRole('button', { name: 'Delete again' }).click();
			await expect(page.getByText(
				result === 204 ? 'Expense deleted.' : 'Expense is not in your ledger.', { exact: true }
			)).toBeVisible();
			expect(deletes).toBe(2);
		} else {
			await cancel.click();
			expect(deletes).toBe(1);
		}
		await expect(page.getByRole('dialog', { name: 'Edit expense' })).toBeHidden();
		await expect.poll(() => [historyReads, overviewReads]).toEqual([2, 2]);
		if (removed) {
			await expect(page.getByText('No expenses match these filters.')).toBeVisible();
			await page.getByRole('button', { name: 'Back to Overview' }).click();
			await expect(page.getByText('$42.50')).toHaveCount(0);
			await expect(page.getByRole('heading', { name: 'Overview' })).toBeFocused();
		}
	});
}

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
		const search = page.getByRole('searchbox', { name: 'Search title or note' });
		const apply = page.getByRole('button', { name: 'Search', exact: true });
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
		const sheet = page.getByRole('dialog', { name: operation === 'create' ? 'New expense' : 'Edit expense' });
		if (operation === 'edit') {
			await history.click();
			await page.getByRole('button', { name: /Market/ }).click();
		} else {
			await nav.getByRole('button', { name: 'Add expense' }).click();
			await sheet.getByLabel('Amount').fill('30.00');
			await sheet.getByRole('button', { name: 'Groceries' }).click();
		}
		const title = sheet.getByLabel('What was it?');
		await title.fill(saved.title);
		await sheet.getByRole('button', { name: operation === 'create' ? 'Save expense' : 'Save changes' }).click();
		try {
			await dispatched.promise;
			await expect(title).toBeDisabled();
			await expect(sheet.getByRole('button', { name: 'Close expense sheet' })).toBeDisabled();
			await page.keyboard.press('Escape');
			await expect(sheet).toBeVisible();
			await expect(title).toHaveValue(saved.title);
			expect(historyReads).toBe(operation === 'create' ? 0 : 1);
		} finally {
			hold.resolve();
		}
		await expect(sheet).toBeHidden();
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
	const sheet = page.getByRole('dialog', { name: 'New expense' });
	await sheet.getByLabel('What was it?').fill('Coffee');
	await sheet.getByLabel('Amount').fill('4.00');
	await sheet.getByRole('button', { name: 'Groceries' }).click();
	const save = sheet.getByRole('button', { name: 'Save expense' });
	const error = sheet.getByRole('alert');
	await save.click();
	await expect(error).toHaveText('Could not save the expense. Please try again.');
	expect(posts).toBe(0);
	csrfFails = false;
	await save.click();
	await expect(error).toHaveText('Check the amount and other expense details.');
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

test('saving from Account refreshes both retained History pages without applying the draft search', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: dashboard }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	const market = dashboard.recentExpenses[0];
	const older = { ...market, id: 2, title: 'Older market' };
	const saved = { ...market, id: 3, title: 'Fresh market' };
	const reads: Array<[string | null, string | null]> = [];
	let committed = false;
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => {
		if (route.request().method() === 'POST') {
			committed = true;
			return route.fulfill({ status: 201, json: saved });
		}
		const params = new URL(route.request().url()).searchParams;
		const cursor = params.get('cursor');
		reads.push([params.get('query'), cursor]);
		const items = cursor ? [older] : committed ? [saved, market] : [market];
		return route.fulfill({ json: { items, nextCursor: cursor ? null : 'older' } });
	});

	await page.goto('/');
	const nav = page.getByRole('navigation', { name: 'Main navigation' });
	await nav.getByRole('button', { name: 'History' }).click();
	await page.getByRole('button', { name: 'Load more' }).click();
	await expect(page.getByText(older.title, { exact: true })).toBeVisible();
	const search = page.getByLabel('Search title or note');
	await search.fill('unapplied draft');
	await page.getByRole('button', { name: 'Profile' }).click();
	await page.getByRole('menuitem', { name: 'Account settings' }).click();

	await nav.getByRole('button', { name: 'Add expense' }).click();
	const sheet = page.getByRole('dialog', { name: 'New expense' });
	await sheet.getByLabel('What was it?').fill(saved.title);
	await sheet.getByLabel('Amount').fill('30.00');
	await sheet.getByRole('button', { name: 'Groceries' }).click();
	await sheet.getByRole('button', { name: 'Save expense' }).click();
	await expect(sheet).toBeHidden();
	await page.getByRole('button', { name: 'Back' }).click();

	await expect(search).toHaveValue('unapplied draft');
	await expect(page.getByText(saved.title, { exact: true })).toBeVisible();
	await expect(page.getByText(older.title, { exact: true })).toBeVisible();
	expect(reads).toEqual([[null, null], [null, 'older'], [null, null], [null, 'older']]);
});

test('a superseded edit refresh cannot steal focus or reload extra pages', async ({ page }) => {
	await mockLedger(page);
	const manyCategories = [...categories, { id: 3, name: 'Third' }, { id: 4, name: 'Fourth' }, { id: 5, name: 'Old hint' }];
	await page.route('**/api/categories', (route) => route.fulfill({ json: manyCategories }));
	const oldOverview = { ...dashboard, currencies: [{ ...dashboard.currencies[0], categories: [{ categoryId: 5, amountMinor: '4250' }] }] };
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: oldOverview }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	const market = dashboard.recentExpenses[0];
	const saved = { ...market, date: '2000-01-01' };
	const fresh = { ...market, id: 2, title: 'New search result' };
	const held = Promise.withResolvers<void>();
	const refreshed = Promise.withResolvers<void>();
	let edited = false;
	let refreshes = 0;
	await page.route(/\/api\/expenses(?:\?.*)?$/, async (route) => {
		const query = new URL(route.request().url()).searchParams.get('query');
		if (query) return route.fulfill({ json: { items: [fresh], nextCursor: null } });
		if (!edited) return route.fulfill({ json: { items: [market], nextCursor: 'later' } });
		refreshes++;
		refreshed.resolve();
		await held.promise;
		return route.fulfill({ json: { items: [market], nextCursor: 'later' } });
	});
	await page.route('**/api/expenses/1', (route) => {
		edited = true;
		return route.fulfill({ json: saved });
	});

	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible();
	const nav = page.getByRole('navigation', { name: 'Main navigation' });
	await nav.getByRole('button', { name: 'History' }).click();
	await page.getByRole('button', { name: /Market/ }).click();
	const edit = page.getByRole('dialog', { name: 'Edit expense' });
	await edit.getByRole('button', { name: 'Save changes' }).click();
	try {
		await refreshed.promise;
		await expect(edit).toBeHidden();
		const search = page.getByRole('searchbox');
		await search.fill('New search');
		await page.getByRole('button', { name: 'Search', exact: true }).click();
		await expect(page.getByText(fresh.title, { exact: true })).toBeVisible();
		await nav.getByRole('button', { name: 'Add expense' }).click();
		const add = page.getByRole('dialog', { name: 'New expense' });
		await expect(add.getByRole('button', { name: 'Old hint' })).toHaveCount(0);
		const response = page.waitForResponse((value) => value.url().endsWith('/api/expenses'));
		held.resolve();
		await (await response).finished();
		await expect(add.getByLabel('Amount')).toBeFocused();
		expect(refreshes).toBe(1);
	} finally {
		held.resolve();
	}
});

test('shows an Overview refresh failure and prevents edits from stale recent rows', async ({ page }) => {
	await mockLedger(page);
	let reads = 0;
	const edited = { ...dashboard.recentExpenses[0], title: 'Updated market' };
	await page.route('**/api/expenses/dashboard', (route) => {
		if (++reads === 2) return route.fulfill({ status: 500 });
		return route.fulfill({ json: reads === 1 ? dashboard : { ...dashboard, recentExpenses: [edited] } });
	});
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	await page.route('**/api/expenses/1', (route) => route.fulfill({ json: edited }));

	await page.goto('/');
	const row = page.getByRole('button', { name: 'Edit Market' });
	await row.click();
	await page.getByRole('dialog', { name: 'Edit expense' }).getByRole('button', { name: 'Save changes' }).click();
	await expect(page.getByRole('alert')).toHaveText('Could not refresh Overview. Totals may be out of date.');
	await row.focus();
	await expect(row).not.toBeFocused();
	await page.getByRole('button', { name: 'Retry' }).click();
	await expect(page.getByRole('button', { name: 'Edit Updated market' })).toBeVisible();
	await expect(page.getByRole('alert')).toHaveCount(0);
});

test('distinguishes no current-month spending from no expenses', async ({ page }) => {
	await mockLedger(page);
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { ...dashboard, currencies: [] } }));

	await page.goto('/');

	await expect(page.getByRole('heading', { name: 'No spending in August yet.' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Add your first expense to see where it goes.' })).toHaveCount(0);
	await expect(page.getByRole('navigation').getByRole('button', { name: 'Add expense' })).toBeVisible();
	await expect(page.getByText('Market')).toBeVisible();
});
