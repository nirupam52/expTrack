import { expect, test } from '@playwright/test';

test('uses the system palette and restores explicit device choices after reload', async ({ page }) => {
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: { email: 'test@example.com', defaultCurrency: 'USD', createdAt: '2026-01-15T10:30:00Z' } }));
	await page.route('**/api/categories', (route) => route.fulfill({ json: [] }));
	await page.route('**/api/expenses/dashboard', (route) => route.fulfill({ json: { month: '2026-08', currencies: [], recentExpenses: [] } }));
	await page.emulateMedia({ colorScheme: 'dark' });
	await page.goto('/');
	const body = page.locator('body');
	await expect(body).toHaveCSS('background-color', 'rgb(16, 25, 22)');

	async function openTheme() {
		await page.getByRole('button', { name: 'Profile' }).click();
		await page.getByRole('menuitem', { name: 'Account settings' }).click();
		return page.getByRole('group', { name: 'Theme' });
	}

	let theme = await openTheme();
	await theme.getByRole('button', { name: 'Light' }).click();
	await expect(body).toHaveCSS('background-color', 'rgb(251, 248, 241)');
	await page.reload();
	await expect(body).toHaveCSS('background-color', 'rgb(251, 248, 241)');
	theme = await openTheme();
	await expect(theme.getByRole('button', { name: 'Light' })).toHaveAttribute('aria-pressed', 'true');
	await theme.getByRole('button', { name: 'Dark' }).click();
	await page.emulateMedia({ colorScheme: 'light' });
	await expect(body).toHaveCSS('background-color', 'rgb(16, 25, 22)');
	await theme.getByRole('button', { name: 'System' }).click();
	await expect(body).toHaveCSS('background-color', 'rgb(251, 248, 241)');
	await page.emulateMedia({ colorScheme: 'dark' });
	await expect(body).toHaveCSS('background-color', 'rgb(16, 25, 22)');
});