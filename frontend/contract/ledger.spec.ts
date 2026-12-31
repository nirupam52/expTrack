import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from '@playwright/test';

const sessionPath = '/api/auth/session';
const dashboardPath = '/api/expenses/dashboard';

function navigation(page: Page) {
	return page.getByRole('navigation', { name: 'Main navigation' });
}

async function navigate(page: Page, name: 'Overview' | 'Add expense' | 'History') {
	await navigation(page).getByRole('button', { name, exact: true }).click();
}

async function openAccount(page: Page) {
	await page.getByRole('button', { name: 'Profile', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Account settings' }).click();
}

async function enterCredentials(page: Page, email: string, password: string) {
	await page.getByLabel('Email', { exact: true }).fill(email);
	await page.getByLabel('Password', { exact: true }).fill(password);
}

async function register(page: Page, email: string, password: string) {
	await page.goto('/');
	await page.getByRole('tab', { name: 'Create account', exact: true }).click();
	await enterCredentials(page, email, password);
	await page.getByLabel('Default currency').fill('USD');
	await page.getByRole('button', { name: 'Create account', exact: true }).click();
	await expect(navigation(page)).toBeVisible();
}

async function signIn(page: Page, email: string, password: string) {
	await enterCredentials(page, email, password);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}

type Draft = { title: string; amount: string; category: string; date: string; note: string };

async function fillExpense(page: Page, { title, amount, category, date, note }: Draft) {
	await page.getByLabel('What was it?').fill(title);
	await page.getByLabel('Amount', { exact: true }).fill(amount);
	const categoryButton = page.getByRole('button', { name: category, exact: true });
	if (!(await categoryButton.isVisible())) await page.getByRole('button', { name: /^All \d+$/ }).click();
	await categoryButton.click();
	await page.getByRole('button', { name: /^Pick date/ }).click();
	await page.getByLabel('Custom date', { exact: true }).fill(date);
	await page.getByLabel('Note (optional)').fill(note);
}

async function addExpense(page: Page, draft: Draft) {
	await navigate(page, 'Add expense');
	await fillExpense(page, draft);
	await page.getByRole('button', { name: 'Save expense', exact: true }).click();
	await expect(page.getByRole('dialog', { name: 'New expense' })).toBeHidden();
}

function expenseRow(page: Page, title: string) {
	return page.getByRole('listitem').filter({ has: page.getByText(title, { exact: true }) });
}

async function expectUsdTotal(page: Page, amount: string) {
	await navigate(page, 'Overview');
	const total = page.getByRole('region', { name: 'Total spending in USD' });
	await expect(total.getByText(amount, { exact: true })).toBeVisible();
}

test('a real account owns its ledger, keeps recorded currency, and can revoke its sessions', async ({
	page, browser, baseURL, playwright
}) => {
	const run = randomUUID();
	const email = `owner-${run}@example.com`;
	const otherEmail = `other-${run}@example.com`;
	const password = `Original-${run}`;
	const newPassword = `Replacement-${run}`;
	const otherPassword = `Other-${run}`;

	const month = await test.step('register and resume the authenticated session after reload', async () => {
		expect((await page.request.get(sessionPath)).status()).toBe(401);
		await register(page, email, password);
		await page.reload();
		await openAccount(page);
		await expect(page.getByText(email, { exact: true })).toBeVisible();
		await expect(page.getByLabel('Currency', { exact: true })).toHaveValue('USD');
		// Use the runtime's current reporting month, not the runner's local date or timezone.
		const dashboard = await page.request.get(dashboardPath);
		await expect(dashboard).toBeOK();
		const { month } = await dashboard.json();
		expect(month).toMatch(/^\d{4}-\d{2}$/);
		return month as string;
	});

	const market: Draft = {
		title: 'Market basket', amount: '90071992547409.93', category: 'Groceries',
		date: `${month}-05`, note: 'Morning market'
	};
	const parking: Draft = {
		title: 'Parking meter', amount: '0.20', category: 'Transportation',
		date: `${month}-07`, note: 'Street parking'
	};
	const edited: Draft = {
		...market, title: 'Market receipt', amount: '90071992547409.97',
		category: 'Transportation', date: `${month}-06`
	};

	await test.step('record expenses and display an exact current-month total', async () => {
		await addExpense(page, market);
		await addExpense(page, parking);
		await expectUsdTotal(page, '$90,071,992,547,410.13');
		await navigate(page, 'History');
		const row = expenseRow(page, market.title);
		await expect(row.getByText('$90,071,992,547,409.93', { exact: true })).toBeVisible();
		await expect(row).toContainText('Groceries');
	});

	const secondary = await browser.newPage({ baseURL, locale: 'en-US' });
	const other = await browser.newPage({ baseURL, locale: 'en-US' });
	try {
		await test.step('apply the new default only to newly opened forms', async () => {
			// Use dates outside the current reporting month so these saves do not change the USD dashboard.
			const openDraft: Draft = {
				title: 'Open USD draft', amount: '12.34', category: 'Groceries', date: '2000-01-01', note: ''
			};
			await secondary.goto('/');
			await signIn(secondary, email, password);
			await navigate(secondary, 'Add expense');
			await fillExpense(secondary, openDraft);

			await openAccount(page);
			await page.getByLabel('Currency', { exact: true }).fill('JPY');
			await page.getByRole('button', { name: 'Save default currency' }).click();
			await expect(page.getByRole('status')).toHaveText('Default currency saved.');
			await page.reload();
			await openAccount(page);
			await expect(page.getByLabel('Currency', { exact: true })).toHaveValue('JPY');

			await secondary.getByRole('button', { name: 'Save expense', exact: true }).click();
			await expect(secondary.getByRole('dialog', { name: 'New expense' })).toBeHidden();
			await navigate(secondary, 'History');
			await expect(expenseRow(secondary, openDraft.title).getByText('$12.34', { exact: true })).toBeVisible();
			await navigate(secondary, 'Add expense');
			const nextDraft = secondary.getByRole('dialog', { name: 'New expense' });
			await expect(nextDraft.getByText('JPY · captured', { exact: true })).toBeVisible();
			await nextDraft.getByRole('button', { name: 'Close expense sheet' }).click();

			await addExpense(page, { ...openDraft, title: 'New JPY expense', amount: '1234' });
			await navigate(page, 'History');
			await expect(expenseRow(page, 'New JPY expense').getByText('¥1,234', { exact: true })).toBeVisible();
		});

		await test.step('edit an expense without changing its recorded currency', async () => {
			await expenseRow(page, market.title).getByRole('button', { name: new RegExp(market.title) }).click();
			const editForm = page.getByRole('dialog', { name: 'Edit expense' });
			await expect(editForm.getByText('USD · recorded', { exact: true })).toBeVisible();
			await expect(page.getByLabel('Amount', { exact: true })).toHaveValue(market.amount);
			await fillExpense(page, edited);
			await page.getByRole('button', { name: 'Save changes', exact: true }).click();
			const row = expenseRow(page, edited.title);
			await expect(row.getByText('$90,071,992,547,409.97', { exact: true })).toBeVisible();
			await expect(row).toContainText('Transportation');
			await expect(row).toContainText('Morning market');
			await expectUsdTotal(page, '$90,071,992,547,410.17');
		});

		await test.step('keep two owner sessions and isolate a different account', async () => {
			const session = await secondary.request.get(sessionPath);
			await expect(session).toBeOK();
			expect(await session.json()).toMatchObject({ email, defaultCurrency: 'JPY' });

			await register(other, otherEmail, otherPassword);
			await expect(other.getByRole('heading', { name: 'Add your first expense to see where it goes.' })).toBeVisible();
			await navigate(other, 'History');
			await expect(other.getByText('No expenses yet.')).toBeVisible();
		});

		await test.step('filter history by note, category, and an inclusive date range', async () => {
			await navigate(page, 'History');
			const row = expenseRow(page, edited.title);
			const parkingRow = expenseRow(page, parking.title);
			const apply = page.getByRole('button', { name: 'Search', exact: true });
			const empty = page.getByText('No expenses match these filters.');
			await expect(parkingRow).toBeVisible();
			await page.getByLabel('Search title or note').fill('MORNING MARKET');
			await apply.click();
			await expect(parkingRow).toHaveCount(0);
			await expect(row).toBeVisible();

			const filters = page.getByRole('group', { name: 'History filters' });
			const categoryPicker = page.getByRole('dialog', { name: 'Category' });
			await filters.getByRole('button', { name: 'All categories' }).click();
			await categoryPicker.getByRole('button', { name: 'Groceries' }).click();
			await expect(empty).toBeVisible();
			await filters.getByRole('button', { name: 'Groceries', exact: true }).click();
			await categoryPicker.getByRole('button', { name: 'Transportation' }).click();
			await expect(row).toBeVisible();

			async function filterDate(date: string) {
				await filters.getByRole('button', { name: /^Dates:/ }).click();
				const picker = page.getByRole('dialog', { name: 'Dates' });
				await picker.getByRole('button', { name: 'Custom range' }).click();
				await picker.getByLabel('From', { exact: true }).fill(date);
				await picker.getByLabel('To', { exact: true }).fill(date);
				await picker.getByRole('button', { name: 'Apply range' }).click();
			}
			await filterDate(parking.date);
			await expect(empty).toBeVisible();
			await filterDate(edited.date);
			await expect(row).toBeVisible();
		});

		await test.step('cancel deletion, then confirm it and update the dashboard', async () => {
			const row = expenseRow(page, edited.title);
			await row.getByRole('button', { name: new RegExp(edited.title) }).click();
			const edit = page.getByRole('dialog', { name: 'Edit expense' });
			const remove = edit.getByRole('button', { name: 'Delete expense…', exact: true });
			const dialog = page.getByRole('alertdialog');
			await remove.click();
			await expect(dialog).toContainText(edited.title);
			await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
			await expect(dialog).toBeHidden();
			await expect(edit).toBeVisible();

			await remove.click();
			await dialog.getByRole('button', { name: 'Delete expense', exact: true }).click();
			await expect(dialog).toBeHidden();
			await expect(page.getByText('No expenses match these filters.')).toBeVisible();
			await page.getByRole('button', { name: 'Clear filters' }).click();
			await expect(expenseRow(page, parking.title)).toBeVisible();
			await expect(row).toHaveCount(0);
			await expectUsdTotal(page, '$0.20');
		});

		await test.step('sign out from account settings and sign in again', async () => {
			await openAccount(secondary);
			await secondary.getByRole('button', { name: 'Profile', exact: true }).click();
			await secondary.getByRole('menuitem', { name: 'Sign out', exact: true }).click();
			await expect(secondary.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
			expect((await secondary.request.get(sessionPath)).status()).toBe(401);
			await signIn(secondary, email, password);
			await expect(navigation(secondary)).toBeVisible();
		});

		await test.step('change the password and reject both old sessions and the old password', async () => {
			// Keep the initiating session credentials independently of any Set-Cookie on the change response.
			const initiatingSession = await playwright.request.newContext({
				baseURL, storageState: await page.context().storageState()
			});
			try {
				await expect(await initiatingSession.get(sessionPath)).toBeOK();
				await openAccount(page);
				await page.getByRole('button', { name: 'Change password', exact: true }).click();
				await page.getByLabel('Current password', { exact: true }).fill(password);
				await page.getByLabel('New password', { exact: true }).fill(newPassword);
				await page.getByLabel('Confirm new password', { exact: true }).fill(newPassword);
				await page.getByRole('button', { name: 'Change password', exact: true }).click();
				const signInButton = page.getByRole('button', { name: 'Sign in', exact: true });
				await expect(signInButton).toBeVisible();
				await expect(page.getByRole('status')).toHaveText('Password changed. Sign in again.');
				expect((await initiatingSession.get(sessionPath)).status()).toBe(401);
				expect((await secondary.request.get(sessionPath)).status()).toBe(401);
				const otherSession = await other.request.get(sessionPath);
				await expect(otherSession).toBeOK();
				expect(await otherSession.json()).toMatchObject({ email: otherEmail });

				const rejection = page.waitForResponse((response) =>
					response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/auth/login'
				);
				await signIn(page, email, password);
				expect((await rejection).status()).toBe(401);
				await expect(page.getByRole('alert')).toBeVisible();
				await signIn(page, email, newPassword);
				await expect(navigation(page)).toBeVisible();
				await expectUsdTotal(page, '$0.20');
			} finally {
				await initiatingSession.dispose();
			}
		});
	} finally {
		await Promise.all([secondary.close(), other.close()]);
	}
});
