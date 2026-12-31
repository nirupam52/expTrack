import { expect, test } from '@playwright/test';

test('registers with keyboard-selected auth mode, rune-counted password, and normalized currency', async ({ page }) => {
	await page.route('**/api/auth/session', (route) => route.fulfill({ status: 401, json: {} }));
	await page.route('**/api/auth/csrf', (route) => route.fulfill({ json: { token: 'test-token' } }));
	await page.route('**/api/auth/register', (route) => route.fulfill({ status: 400, json: {} }));
	await page.goto('/');

	const signIn = page.getByRole('tab', { name: 'Sign in' });
	const register = page.getByRole('tab', { name: 'Create account' });
	await expect(signIn).toHaveAttribute('aria-selected', 'true');
	await signIn.press('ArrowRight');
	await expect(register).toBeFocused();
	await expect(register).toHaveAttribute('aria-selected', 'true');

	const panel = page.getByRole('tabpanel', { name: 'Create account' });
	const password = panel.getByLabel('Password', { exact: true });
	const currency = panel.getByLabel('Default currency');
	const submit = panel.getByRole('button', { name: 'Create account', exact: true });
	await panel.getByLabel('Email', { exact: true }).fill('alex@example.com');
	await expect(currency).toHaveValue('USD');
	await currency.fill('jPy');
	await expect(currency).toHaveValue('JPY');

	await password.fill('🦉'.repeat(14));
	await expect(panel.getByText('14 / 64', { exact: true })).toBeVisible();
	await submit.click();
	await expect(password).toBeFocused();
	await expect(panel.getByRole('alert')).toHaveText('Password must be between 15 and 64 characters.');

	const validPassword = '🦉'.repeat(64);
	await password.fill(validPassword);
	await expect(panel.getByText('64 / 64', { exact: true })).toBeVisible();
	const requestPromise = page.waitForRequest((request) => new URL(request.url()).pathname === '/api/auth/register');
	await submit.click();
	const request = await requestPromise;
	expect(request.postDataJSON()).toEqual({ email: 'alex@example.com', password: validPassword, defaultCurrency: 'JPY' });
	await expect(panel.getByRole('alert')).toHaveText('Check the account details and try again.');
	await expect(password).toHaveValue(validPassword);
	await register.press('Home');
	await expect(signIn).toBeFocused();
	await expect(page.getByRole('alert')).toHaveCount(0);
});
