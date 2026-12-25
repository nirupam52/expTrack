import { readFile, writeFile } from 'node:fs/promises';
import { expect, test, type Page } from '@playwright/test';

const seedPath = process.env.CONTRACT_UPGRADE_SEED ?? '';
if (!seedPath) throw new Error('Run bash scripts/verify-upgrade.sh to prepare the upgrade test.');

const owner = { email: 'owner@example.com', password: '🐈'.repeat(32), currency: 'USD' };
const other = { email: 'other@example.com', password: 'Separate ledger password', currency: 'USD' };

type Account = typeof owner;
type Seed = { month: string; ownerCreatedAt: number; otherCreatedAt: number };

const basket = {
	title: 'Market basket', amount: '90071992547409.93', display: '$90,071,992,547,409.93',
	category: 'Groceries', day: '05', note: 'Morning market'
};
const parking = {
	title: 'Parking meter', amount: '0.20', display: '$0.20',
	category: 'Transportation', day: '07', note: 'Street parking'
};
const tram = {
	title: 'Zagreb tram', amount: '12.34', display: 'HRK 12.34',
	category: 'Transportation', day: '06', note: 'Museum stop'
};
const editedTram = { ...tram, amount: '12.35', display: 'HRK 12.35' };
const train = {
	title: 'Train ticket', amount: '1234', display: '¥1,234',
	category: 'Travel', day: '08', note: 'Station counter'
};
const hotel = {
	title: 'Private hotel', amount: '79.60', display: '$79.60',
	category: 'Travel', day: '08', note: 'Other ledger'
};
const coffee = {
	title: 'Coffee after upgrade', amount: '66', display: '¥66',
	category: 'Dining', day: '09', note: 'First Go write'
};

type Expense = typeof basket;

function navigation(page: Page) {
	return page.getByRole('navigation', { name: 'Main navigation' });
}

async function navigate(page: Page, name: 'Dashboard' | 'Add expense' | 'History') {
	await navigation(page).getByRole('button', { name, exact: true }).click();
}

async function authenticate(page: Page, account: Account, register = false) {
	await page.goto('/');
	if (register) await page.getByRole('button', { name: 'Create an account', exact: true }).click();
	await page.getByLabel('Email', { exact: true }).fill(account.email);
	await page.getByLabel('Password', { exact: true }).fill(account.password);
	if (register) await page.getByLabel('Default currency').fill(account.currency);
	await page.getByRole('button', { name: register ? 'Create account' : 'Sign in', exact: true }).click();
	await expect(navigation(page)).toBeVisible();
}

async function openAccount(page: Page) {
	await page.getByRole('button', { name: 'Profile', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Account settings' }).click();
}

async function changeCurrency(page: Page, currency: string) {
	await openAccount(page);
	await page.getByLabel('Currency', { exact: true }).fill(currency);
	await page.getByRole('button', { name: 'Save default currency' }).click();
	await expect(page.getByRole('status')).toHaveText('Default currency saved.');
}

async function accountCreation(page: Page, email: string, defaultCurrency: string) {
	const response = await page.request.get('/api/auth/session');
	await expect(response).toBeOK();
	const session = await response.json();
	expect(session).toMatchObject({ email, defaultCurrency, createdAt: expect.any(String) });
	const instant = Date.parse(session.createdAt);
	expect(instant).toBeGreaterThan(0);
	return instant;
}

async function expectAccount(page: Page, account: Account, defaultCurrency: string, createdAt: number) {
	await openAccount(page);
	await expect(page.getByText(account.email, { exact: true })).toBeVisible();
	await expect(page.getByLabel('Currency', { exact: true })).toHaveValue(defaultCurrency);
	const date = new Intl.DateTimeFormat('en-US', { dateStyle: 'long', timeZone: 'UTC' }).format(createdAt);
	await expect(page.getByText(date, { exact: true })).toBeVisible();
	expect(await accountCreation(page, account.email, defaultCurrency)).toBe(createdAt);
}

async function reportingMonth(page: Page): Promise<string> {
	const response = await page.request.get('/api/expenses/dashboard');
	await expect(response).toBeOK();
	const { month } = await response.json();
	expect(month).toMatch(/^\d{4}-\d{2}$/);
	return month;
}

async function addExpense(page: Page, month: string, expense: Expense) {
	await navigate(page, 'Add expense');
	await page.getByLabel('What was it?').fill(expense.title);
	await page.getByLabel('Amount', { exact: true }).fill(expense.amount);
	await page.getByRole('combobox', { name: /^Category\b/ }).selectOption({ label: expense.category });
	await page.getByLabel('Date', { exact: true }).fill(`${month}-${expense.day}`);
	await page.getByLabel('Note (optional)').fill(expense.note);
	await page.getByRole('button', { name: 'Save expense', exact: true }).click();
	await expect(page.getByLabel('What was it?')).toHaveValue('');
}

function historyRows(page: Page) {
	return page.getByRole('region', { name: 'Expense history' }).getByRole('listitem');
}

function expenseRow(page: Page, title: string) {
	return historyRows(page).filter({ has: page.getByText(title, { exact: true }) });
}

async function expectHistory(page: Page, month: string, ...expenses: Expense[]) {
	await expect(historyRows(page)).toHaveCount(expenses.length);
	for (const expense of expenses) {
		const row = expenseRow(page, expense.title);
		await expect(row.getByText(expense.display, { exact: true })).toBeVisible();
		await expect(row).toContainText(`${expense.category} · ${month}-${expense.day}`);
		await expect(row).toContainText(expense.note);
	}
}

async function expectTotal(page: Page, currency: string, amount: string) {
	const total = page.getByRole('region', { name: `Total spending in ${currency}` });
	await expect(total.getByText(amount, { exact: true })).toBeVisible();
}

async function expectOwnerTotals(page: Page, month: string, yen: string, kuna: string) {
	await navigate(page, 'Dashboard');
	if (await reportingMonth(page) !== month) {
		// An upgrade that runs across a month boundary keeps history but starts a new reporting month.
		await expect(page.getByRole('heading', { name: 'No spending this month yet.' })).toBeVisible();
		return;
	}
	await expectTotal(page, 'JPY', yen);
	const currency = page.getByRole('combobox', { name: /^Dashboard currency:/ });
	await expect(currency.getByRole('option')).toHaveCount(3);
	await currency.selectOption('HRK');
	await expectTotal(page, 'HRK', kuna);
	await currency.selectOption('USD');
	await expectTotal(page, 'USD', '$90,071,992,547,410.13');
	const groceries = page.getByRole('button', { name: /^View Groceries expenses for / });
	await expect(groceries).toContainText('$90,071,992,547,409.93');
}

test('record two private ledgers with the Java application', { tag: '@seed' }, async ({ page, browser, baseURL }) => {
	await authenticate(page, owner, true);
	const month = await reportingMonth(page);
	await addExpense(page, month, basket);
	await addExpense(page, month, parking);
	await changeCurrency(page, 'HRK');
	await addExpense(page, month, tram);
	await changeCurrency(page, 'JPY');
	await addExpense(page, month, train);
	const ownerCreatedAt = await accountCreation(page, owner.email, 'JPY');

	const otherPage = await browser.newPage({ baseURL, locale: 'en-US', timezoneId: 'UTC' });
	try {
		await authenticate(otherPage, other, true);
		await addExpense(otherPage, month, hotel);
		const otherCreatedAt = await accountCreation(otherPage, other.email, 'USD');
		const seed: Seed = { month, ownerCreatedAt, otherCreatedAt };
		await writeFile(seedPath, JSON.stringify(seed));
	} finally {
		await otherPage.close();
	}
});

test('sign in to Go, find the Java expenses, and record a new expense', { tag: '@upgrade' }, async ({ page, browser, baseURL }) => {
	const { month, ownerCreatedAt, otherCreatedAt }: Seed = JSON.parse(await readFile(seedPath, 'utf8'));
	await authenticate(page, owner);
	await expectAccount(page, owner, 'JPY', ownerCreatedAt);
	await expectOwnerTotals(page, month, '¥1,234', tram.display);
	await navigate(page, 'History');
	await expectHistory(page, month, basket, parking, tram, train);

	const apply = page.getByRole('button', { name: 'Apply filters' });
	const currency = page.getByLabel('Currency', { exact: true });
	await currency.fill('USD');
	await apply.click();
	await expectHistory(page, month, basket, parking);
	await currency.fill('HRK');
	await page.getByLabel('Search title or note').fill('MUSEUM STOP');
	await page.getByRole('combobox', { name: /^Category\b/ }).selectOption({ label: 'Transportation' });
	await page.getByLabel('From', { exact: true }).fill(`${month}-06`);
	await page.getByLabel('To', { exact: true }).fill(`${month}-06`);
	await apply.click();
	await expectHistory(page, month, tram);

	await expenseRow(page, tram.title).getByRole('button', { name: 'Edit', exact: true }).click();
	const editForm = page.getByRole('region', { name: 'Edit expense' });
	await expect(editForm.getByText('HRK', { exact: true })).toBeVisible();
	const amount = editForm.getByLabel('Amount', { exact: true });
	await expect(amount).toHaveValue(tram.amount);
	await amount.fill(editedTram.amount);
	await editForm.getByRole('button', { name: 'Save changes', exact: true }).click();
	await expect(expenseRow(page, tram.title).getByText(editedTram.display, { exact: true })).toBeVisible();

	const otherPage = await browser.newPage({ baseURL, locale: 'en-US', timezoneId: 'UTC' });
	try {
		await authenticate(otherPage, other);
		await expectAccount(otherPage, other, 'USD', otherCreatedAt);
		await navigate(otherPage, 'Dashboard');
		if (await reportingMonth(otherPage) === month) await expectTotal(otherPage, 'USD', '$79.60');
		await navigate(otherPage, 'History');
		await expectHistory(otherPage, month, hotel);
	} finally {
		await otherPage.close();
	}

	await addExpense(page, month, coffee);
	await navigate(page, 'History');
	await expectHistory(page, month, basket, parking, editedTram, train, coffee);
});

test('both accounts and their ledgers survive a new Go process', { tag: '@restart' }, async ({ page, browser, baseURL }) => {
	const { month, ownerCreatedAt, otherCreatedAt }: Seed = JSON.parse(await readFile(seedPath, 'utf8'));
	await authenticate(page, owner);
	await expectAccount(page, owner, 'JPY', ownerCreatedAt);
	await expectOwnerTotals(page, month, '¥1,300', editedTram.display);
	await navigate(page, 'History');
	await expectHistory(page, month, basket, parking, editedTram, train, coffee);

	const otherPage = await browser.newPage({ baseURL, locale: 'en-US', timezoneId: 'UTC' });
	try {
		await authenticate(otherPage, other);
		await expectAccount(otherPage, other, 'USD', otherCreatedAt);
		await navigate(otherPage, 'History');
		await expectHistory(otherPage, month, hotel);
	} finally {
		await otherPage.close();
	}
});
