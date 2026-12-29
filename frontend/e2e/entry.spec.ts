import { expect, test } from '@playwright/test';

test('requires a category and keeps only category, date and currency for the next entry', async ({ page }) => {
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: { email: 'test@example.com', defaultCurrency: 'USD', createdAt: '2026-01-15T10:30:00Z' } }));
	await page.route('**/api/categories', (route) => route.fulfill({ json: [{ id: 1, name: 'Groceries' }] }));
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { month: '2026-08', currencies: [], recentExpenses: [] } }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	const writes: unknown[] = [];
	await page.route('**/api/expenses', (route) => {
		const body = route.request().postDataJSON();
		writes.push(body);
		return route.fulfill({ json: { ...body, id: 1, amountMinor: '120', fractionDigits: 2 } });
	});
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/');
	const add = page.getByRole('navigation').getByRole('button', { name: 'Add expense' });
	await add.click();
	const sheet = page.getByRole('dialog', { name: 'New expense' });
	const amount = sheet.getByLabel('Amount');
	const title = sheet.getByLabel('What was it?');
	const category = sheet.getByRole('button', { name: 'Groceries' });
	const yesterday = sheet.getByRole('button', { name: 'Yesterday' });
	const note = sheet.getByLabel('Note (optional)');
	await expect(amount).toBeFocused();
	await amount.fill('1.20');
	await title.fill('Fruit');
	await note.fill('Market');
	await sheet.getByRole('button', { name: 'Save expense', exact: true }).click();
	await expect(sheet.getByRole('alert')).toHaveText('Choose a category');
	expect(writes).toEqual([]);
	await category.click();
	await yesterday.click();
	await sheet.getByRole('button', { name: 'Save + another' }).click();
	await expect(amount).toBeFocused();
	await expect(amount).toHaveValue('');
	await expect(title).toHaveValue('');
	await expect(note).toHaveValue('');
	await expect(category).toHaveAttribute('aria-pressed', 'true');
	await expect(yesterday).toHaveAttribute('aria-pressed', 'true');
	expect(writes).toEqual([expect.objectContaining({ amount: '1.20', title: 'Fruit', categoryId: 1, currency: 'USD', note: 'Market' })]);
});

for (const failure of [400, 500, 502, 503, 504, 'abort'] as const) {
	test(`keeps a draft after a ${failure} save failure`, async ({ page }) => {
		await page.route('**/api/auth/session', (route) => route.fulfill({ json: { email: 'test@example.com', defaultCurrency: 'JPY', createdAt: '2026-01-15T10:30:00Z' } }));
		await page.route('**/api/categories', (route) => route.fulfill({ json: [{ id: 1, name: 'Groceries' }] }));
		await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { month: '2026-08', currencies: [], recentExpenses: [] } }));
		await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
		const gate = Promise.withResolvers<void>();
		const requests: unknown[] = [];
		await page.route('**/api/expenses', async (route) => {
			if (route.request().method() === 'GET') return route.fulfill({ json: { items: [], nextCursor: null } });
			requests.push(route.request().postDataJSON());
			await gate.promise;
			return failure === 'abort' ? route.abort() : route.fulfill({ status: failure, json: { detail: 'No decimal places allowed' } });
		});

		await page.goto('/');
		await page.getByRole('navigation').getByRole('button', { name: 'Add expense' }).click();
		const sheet = page.getByRole('dialog', { name: 'New expense' });
		await sheet.getByLabel('Amount').fill('1200.5');
		await sheet.getByLabel('What was it?').fill('Private draft');
		await sheet.getByRole('button', { name: 'Groceries' }).click();
		await sheet.getByRole('button', { name: 'Yesterday' }).click();
		await sheet.getByLabel('Note (optional)').fill('Private note');
		try {
			await sheet.getByRole('button', { name: 'Save expense', exact: true }).dblclick();
			await expect(sheet.getByRole('button', { name: 'Saving…' })).toBeDisabled();
			await expect(sheet.getByRole('button', { name: 'Close expense sheet' })).toBeDisabled();
			await page.keyboard.press('Escape');
			await expect(sheet).toBeVisible();
		} finally {
			gate.resolve();
		}
		if (failure === 400) {
			await expect(sheet.getByRole('alert')).toHaveText('No decimal places allowed');
			await expect(sheet.getByLabel('Amount')).toBeFocused();
		} else {
			await expect(sheet.getByRole('alert')).toHaveText('Save status unknown. Check History before you try again.');
			if (failure === 'abort') {
				await sheet.getByRole('button', { name: 'Check History (draft kept)' }).click();
				await expect(sheet).toBeHidden();
				await page.getByRole('button', { name: 'Return to draft' }).click();
				await expect(sheet.getByLabel('Amount')).toBeFocused();
				expect(await page.evaluate(() => [Object.keys(localStorage), Object.keys(sessionStorage)])).toEqual([[], []]);
			}
		}
		await expect(sheet.getByLabel('Amount')).toHaveValue('1200.5');
		await expect(sheet.getByLabel('What was it?')).toHaveValue('Private draft');
		await expect(sheet.getByLabel('Note (optional)')).toHaveValue('Private note');
		await expect(sheet.getByRole('button', { name: 'Groceries' })).toHaveAttribute('aria-pressed', 'true');
		await expect(sheet.getByRole('button', { name: 'Yesterday' })).toHaveAttribute('aria-pressed', 'true');
		expect(requests).toEqual([expect.objectContaining({ amount: '1200.5', currency: 'JPY' })]);
	});
}
