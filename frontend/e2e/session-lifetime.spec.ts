import { expect, test, type Page } from '@playwright/test';

const alice = { email: 'alice@example.com', defaultCurrency: 'USD', createdAt: '2026-01-15T10:30:00Z' };
const bob = { ...alice, email: 'bob@example.com' };
const categories = [{ id: 1, name: 'Groceries' }];
const expense = { id: 1, title: 'Alice expense', amountMinor: '3000', categoryId: 1, date: '2026-08-10', currency: 'USD', fractionDigits: 2, note: null };

for (const nextAccount of [alice, bob]) {
	test(`an expired session only restores drafts to their owner (${nextAccount.email})`, async ({ page }) => {
		await mockLedger(page);
		let account: typeof alice | null = alice;
		let writes = 0;
		await page.route('**/api/auth/session', (route) => account ? route.fulfill({ json: account }) : route.fulfill({ status: 401 }));
		await page.route('**/api/auth/csrf', (route) => !account && nextAccount === alice && route.request().headers()['x-exptrack-account']
			? route.fulfill({ status: 401 }) : route.fulfill({ json: { token: 'test-token' } }));
		await page.route('**/api/auth/login', (route) => {
			account = nextAccount;
			return route.fulfill({ status: 204 });
		});
		await page.route('**/api/expenses', (route) => {
			writes++;
			return route.fulfill({ status: route.request().headers()['x-exptrack-account'] === alice.email ? 401 : 500 });
		});

		await page.goto('/');
		const add = page.getByRole('navigation').getByRole('button', { name: 'Add expense' });
		await add.click();
		const sheet = page.getByRole('dialog', { name: 'New expense' });
		await sheet.getByLabel('What was it?').fill('Private draft');
		await sheet.getByLabel('Amount').fill('3.00');
		await sheet.getByRole('button', { name: 'Groceries' }).click();
		account = null;
		await sheet.getByRole('button', { name: 'Save expense', exact: true }).click();
		await expect(page.getByText('Your session ended. Sign in again.')).toBeVisible();
		await expect(sheet).toHaveCount(0);
		expect(writes).toBe(nextAccount === alice ? 0 : 1);

		await page.getByLabel('Email').fill(nextAccount.email);
		await page.getByLabel('Password', { exact: true }).fill('account-password-123');
		await page.getByRole('button', { name: 'Sign in', exact: true }).click();
		if (nextAccount === alice) {
			await page.getByRole('button', { name: 'Return to draft' }).click();
			await expect(sheet.getByLabel('What was it?')).toHaveValue('Private draft');
			await expect(sheet.getByLabel('Amount')).toHaveValue('3.00');
			await expect(sheet.getByText('Save status unknown.', { exact: false })).toHaveCount(0);
		} else {
			await add.click();
			await expect(sheet.getByLabel('What was it?')).toHaveValue('');
			await expect(page.getByRole('button', { name: 'Return to draft' })).toHaveCount(0);
		}
	});
}

test('signing out in one tab clears another tab without waiting for a ledger action', async ({ page, context }) => {
	let signedIn = true;
	await context.route('**/api/auth/session', (route) => signedIn ? route.fulfill({ json: alice }) : route.fulfill({ status: 401 }));
	await context.route('**/api/categories', (route) => route.fulfill({ json: categories }));
	await context.route('**/api/expenses/dashboard', (route) => route.fulfill({
		json: { month: '2026-08', currencies: [], recentExpenses: [expense] }
	}));
	await context.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	await context.route('**/api/auth/logout', (route) => {
		signedIn = false;
		return route.fulfill({ status: 204 });
	});
	const second = await context.newPage();
	await Promise.all([page.goto('/'), second.goto('/')]);
	await expect(second.getByText(expense.title, { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Profile' }).click();
	await page.getByRole('menuitem', { name: 'Sign out' }).click();
	await expect(second.getByText('Your session ended. Sign in again.')).toBeVisible();
	await expect(second.getByText(expense.title, { exact: true })).toHaveCount(0);
});

async function mockLedger(page: Page) {
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: alice }));
	await page.route('**/api/categories', (route) => route.fulfill({ json: categories }));
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { month: '2026-08', currencies: [], recentExpenses: [] } }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
}

for (const retry of ['sign-in', 'new account', 'sign-out'] as const) {
	test(`keeps failed initialization private through ${retry}`, async ({ page }) => {
		await mockLedger(page);
		let account = alice;
		let expired = false;
		const reads: string[] = [];
		await page.route('**/api/auth/session', (route) => expired ? route.fulfill({ status: 401 }) : route.fulfill({ json: account }));
		await page.route('**/api/categories', (route) => account === alice ? route.fulfill({ status: 500 }) : route.fulfill({ json: categories }));
		await page.route('**/api/auth/login', (route) => {
			account = bob;
			expired = false;
			return route.fulfill({ status: 204 });
		});
		await page.route('**/api/auth/logout', (route) => route.fulfill({ status: 204 }));
		await page.route('**/api/expenses', (route) => {
			reads.push(account.email);
			const items = [account === alice ? expense : { ...expense, id: 2, title: 'Bob expense' }];
			return route.fulfill({ json: { items, nextCursor: null } });
		});

		await page.goto('/');
		await expect(page.getByRole('heading', { name: 'Your ledger is unavailable.' })).toBeVisible();
		const history = page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' });
		await expect(history).toBeDisabled();
		if (retry === 'sign-out') {
			await page.getByRole('button', { name: 'Profile' }).click();
			await page.getByRole('menuitem', { name: 'Sign out' }).click();
			await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();
			expect(reads).toEqual([]);
			return;
		}
		if (retry === 'sign-in') expired = true;
		else account = bob;
		await page.getByRole('button', { name: 'Retry' }).click();
		if (retry === 'sign-in') {
			await page.getByLabel('Email').fill(bob.email);
			await page.getByLabel('Password', { exact: true }).fill('account-password-123');
			await page.getByRole('button', { name: 'Sign in' }).click();
		}
		await history.click();
		await expect(page.getByText('Bob expense', { exact: true })).toBeVisible();
		await expect(page.getByText('Alice expense', { exact: true })).toHaveCount(0);
		expect(reads).toEqual([bob.email]);
	});
}

test('blocks password changes and logout during a currency save', async ({ page }) => {
	await mockLedger(page);
	const hold = Promise.withResolvers<void>();
	let passwordChanges = 0;
	let logouts = 0;
	await page.route('**/api/account/default-currency', async (route) => {
		await hold.promise;
		return route.fulfill({ json: { ...alice, defaultCurrency: 'EUR' } });
	});
	await page.route('**/api/account/password', (route) => {
		passwordChanges++;
		return route.fulfill({ status: 204 });
	});
	await page.route('**/api/auth/logout', (route) => {
		logouts++;
		return route.fulfill({ status: 204 });
	});

	await page.goto('/');
	const profile = page.getByRole('button', { name: 'Profile' });
	await profile.click();
	await page.getByRole('menuitem', { name: 'Account settings' }).click();
	await page.getByRole('button', { name: 'Change password' }).click();
	await page.getByLabel('Current password').fill('old-password-1234');
	await page.getByLabel('New password', { exact: true }).fill('fresh-password-5678');
	await page.getByLabel('Confirm new password').fill('fresh-password-5678');
	await page.getByRole('textbox', { name: 'Currency' }).fill('EUR');
	const password = page.getByRole('button', { name: 'Change password' });
	try {
		await Promise.all([
			page.waitForRequest('**/api/account/default-currency'),
			page.getByRole('button', { name: 'Save default currency' }).click()
		]);
		await expect(password).toBeDisabled();
		await expect(profile).toBeDisabled();
		await expect(page.getByRole('button', { name: 'Sign out' })).toBeDisabled();
		expect(passwordChanges).toBe(0);
		expect(logouts).toBe(0);
	} finally {
		hold.resolve();
	}
	await expect(password).toBeEnabled();
	await expect(profile).toBeEnabled();
});

test('a failed pending logout keeps History and its applied filters', async ({ page }) => {
	await mockLedger(page);
	const hold = Promise.withResolvers<void>();
	await page.route(/\/api\/expenses(?:\?.*)?$/, (route) => route.fulfill({ json: { items: [expense], nextCursor: null } }));
	await page.route('**/api/auth/logout', async (route) => {
		await hold.promise;
		return route.fulfill({ status: 500 });
	});
	await page.goto('/');
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'History' }).click();
	const search = page.getByLabel('Search title or note');
	await search.fill('Alice');
	await page.getByRole('button', { name: /^(Apply filters|Search)$/ }).click();
	await expect(page.getByText(expense.title, { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Profile' }).click();
	try {
		await Promise.all([page.waitForRequest('**/api/auth/logout'), page.getByRole('menuitem', { name: 'Sign out' }).click()]);
		await search.focus();
		await expect(search).not.toBeFocused();
	} finally {
		hold.resolve();
	}
	await expect(page.getByRole('alert')).toHaveText('Could not sign out. Please try again.');
	await expect(search).toHaveValue('Alice');
	await expect(page.getByText(expense.title, { exact: true })).toBeVisible();
});
