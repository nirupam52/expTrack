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
	const save = sheet.getByRole('button', { name: 'Save expense', exact: true });
	await save.click();
	await expect(sheet.getByRole('alert').filter({ hasText: 'Enter an amount.' })).toBeVisible();
	await expect(sheet.getByRole('alert').filter({ hasText: 'Choose a category' })).toBeVisible();
	await expect(amount).toBeFocused();
	expect(writes).toEqual([]);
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

test('keeps the sheet heading and save action visible when the viewport shrinks', async ({ page }) => {
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: { email: 'test@example.com', defaultCurrency: 'USD', createdAt: '2026-01-15T10:30:00Z' } }));
	await page.route('**/api/categories', (route) => route.fulfill({ json: [{ id: 1, name: 'Groceries' }] }));
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { month: '2026-08', currencies: [], recentExpenses: [] } }));
	await page.setViewportSize({ width: 320, height: 640 });
	await page.goto('/');
	await page.getByRole('navigation').getByRole('button', { name: 'Add expense' }).click();
	const sheet = page.getByRole('dialog', { name: 'New expense' });
	await page.setViewportSize({ width: 320, height: 350 });
	const note = sheet.getByLabel('Note (optional)');
	await note.focus();
	const heading = sheet.getByRole('heading');
	const save = sheet.getByRole('button', { name: 'Save expense', exact: true });
	await expect.poll(async () => {
		const [top, field, footer] = await Promise.all([heading.boundingBox(), note.boundingBox(), save.boundingBox()]);
		return top!.y >= 0 && top!.y + top!.height <= field!.y &&
			field!.y + field!.height <= footer!.y && footer!.y + footer!.height <= 350;
	}).toBe(true);
});

for (const [currency, digits] of [['IRR', 2], ['KWD', 3]] as const) {
	test(`uses server precision hints for ${currency} without rounding a backdated save`, async ({ page }) => {
		const recent = { id: 1, title: 'Recent expense', date: '2026-08-17', categoryId: 1, amountMinor: '1200', currency, fractionDigits: digits, note: null };
		await page.route('**/api/auth/session', (route) => route.fulfill({ json: { email: 'test@example.com', defaultCurrency: currency, createdAt: '2026-01-15T10:30:00Z' } }));
		await page.route('**/api/categories', (route) => route.fulfill({ json: [{ id: 1, name: 'Groceries' }] }));
		await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { month: '2026-08', currencies: [], recentExpenses: [recent] } }));
		await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
		await page.route('**/api/expenses', (route) => {
			const draft = route.request().postDataJSON();
			expect(draft.amount).toBe('12.0');
			expect(draft.date).toBe('2000-01-01');
			return route.fulfill({ json: { ...recent, id: 2, title: draft.title, date: draft.date, amountMinor: `${12 * 10 ** digits}` } });
		});
		await page.goto('/');
		const latest = page.getByRole('button', { name: 'Edit Recent expense' });
		await latest.click();
		const edit = page.getByRole('dialog', { name: 'Edit expense' });
		const placeholder = `0.${'0'.repeat(digits)}`;
		await expect(edit.getByLabel('Amount')).toHaveAttribute('placeholder', placeholder);
		await edit.getByRole('button', { name: 'Close expense sheet' }).click();
		await expect(latest).toBeFocused();

		const add = page.getByRole('navigation').getByRole('button', { name: 'Add expense' });
		await add.click();
		const sheet = page.getByRole('dialog', { name: 'New expense' });
		await expect(sheet.getByLabel('Amount')).toHaveAttribute('placeholder', placeholder);
		await sheet.getByLabel('Amount').fill('12.0');
		await sheet.getByLabel('What was it?').fill('Old expense');
		await sheet.getByRole('button', { name: 'Groceries' }).click();
		await sheet.getByRole('button', { name: 'Pick date' }).click();
		await sheet.getByLabel('Custom date').fill('2000-01-01');
		await expect(sheet.getByRole('button', { name: 'Pick date: Jan 1, 2000' })).toContainText('Jan 1, 2000');
		await sheet.getByRole('button', { name: 'Save expense', exact: true }).click();
		await expect(page.getByRole('status')).toContainText('Saved “Old expense”');
		await expect(add).toBeFocused();
		await expect(latest).toBeVisible();
	});
}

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
			await sheet.getByRole('button', { name: failure === 'abort' ? 'Save + another' : 'Save expense', exact: true }).dblclick();
			await expect(sheet.getByRole('button', { name: 'Saving…' })).toBeDisabled();
			await expect(sheet.getByLabel('Amount')).toBeDisabled();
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
			await expect(sheet.getByRole('alert')).toContainText('Saving again can create a duplicate');
			if (failure === 'abort') {
				await sheet.getByRole('button', { name: 'View History (draft kept)' }).click();
				await expect(sheet).toBeHidden();
				await page.getByRole('button', { name: 'Return to draft' }).click();
				await expect(sheet.getByLabel('Amount')).toBeFocused();
				await expect(sheet.getByRole('alert')).toContainText('Saving again can create a duplicate');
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
