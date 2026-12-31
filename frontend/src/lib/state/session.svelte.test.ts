import { afterEach, beforeEach, expect, test, vi } from 'vitest';

import { errorResponse, jsonResponse, stubFetch } from '../testing/fetch-stub.ts';
import { session } from './session.svelte.ts';
import type { Session } from '../api/types.ts';

const sampleSession: Session = {
	email: 'ada@example.com',
	defaultCurrency: 'USD',
	createdAt: '2024-01-15T10:30:00Z'
};

beforeEach(() => {
	session.current = null;
});

afterEach(() => {
	vi.unstubAllGlobals();
});

test.each([
	{ field: 'email', override: { email: 'ada!@example.com' } },
	{ field: 'creation date', override: { createdAt: null } }
])('load() rejects a session with an invalid $field', async ({ override }) => {
	stubFetch((url) => (url === '/api/auth/session' ? jsonResponse({ ...sampleSession, ...override }) : errorResponse(404)));

	await expect(session.load()).rejects.toThrow();
	expect(session.current).toBeNull();
});

test('load() clears an existing session on 401', async () => {
	session.current = sampleSession;
	stubFetch((url) => (url === '/api/auth/session' ? errorResponse(401) : errorResponse(404)));

	await session.load();

	expect(session.current).toBeNull();
});

test('load() rethrows on a non-401 failure', async () => {
	stubFetch((url) => (url === '/api/auth/session' ? errorResponse(500) : errorResponse(404)));

	await expect(session.load()).rejects.toThrow();
});

test('authenticate() with sign-in issues exactly one login POST and no register POST', async () => {
	const calls = stubFetch((url) => (url === '/api/auth/login' ? jsonResponse(null) : errorResponse(404)));

	await session.authenticate({ mode: 'sign-in', email: 'ada@example.com', password: 'hunter2', defaultCurrency: 'usd' });

	const registerCalls = calls.filter((call) => call.url === '/api/auth/register');
	const loginCalls = calls.filter((call) => call.url === '/api/auth/login');
	expect(registerCalls).toHaveLength(0);
	expect(loginCalls).toHaveLength(1);
	expect(loginCalls[0].method).toBe('POST');
});

test('authenticate() registers with a normalized currency before signing in', async () => {
	const calls = stubFetch((url) =>
		url === '/api/auth/register' || url === '/api/auth/login' ? jsonResponse(null) : errorResponse(404)
	);

	await session.authenticate({ mode: 'register', email: 'ada@example.com', password: 'hunter2', defaultCurrency: ' eur ' });

	expect(calls.filter(({ method }) => method === 'POST')).toEqual([
		{ method: 'POST', url: '/api/auth/register', body: { email: 'ada@example.com', password: 'hunter2', defaultCurrency: 'EUR' } },
		expect.objectContaining({ url: '/api/auth/login' })
	]);
});

test('authenticate() rejects and leaves the session empty when login fails', async () => {
	stubFetch((url) => (url === '/api/auth/login' ? errorResponse(401) : errorResponse(404)));

	await expect(
		session.authenticate({ mode: 'sign-in', email: 'ada@example.com', password: 'wrong', defaultCurrency: '' })
	).rejects.toMatchObject({ status: 401 });
	expect(session.current).toBeNull();
});
