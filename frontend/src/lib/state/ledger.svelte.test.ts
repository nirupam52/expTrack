import { afterEach, expect, test, vi } from 'vitest';

import { errorResponse, jsonResponse, stubFetch } from '../testing/fetch-stub.ts';
import { ledger } from './ledger.svelte.ts';
import type { Dashboard, Expense, ExpenseHistoryFilters, ExpensePage } from '../api/types.ts';

const sampleExpense: Expense = {
	id: 42,
	title: 'Coffee',
	amountMinor: '450',
	categoryId: 3,
	date: '2024-01-05',
	currency: 'USD',
	fractionDigits: 2,
	note: null
};

const sampleDashboard: Dashboard = {
	month: '2024-01',
	currencies: [{ currency: 'USD', fractionDigits: 2, totalMinor: '450', categories: [{ categoryId: 3, amountMinor: '450' }] }],
	recentExpenses: [sampleExpense]
};

afterEach(() => {
	vi.unstubAllGlobals();
});

test('history() with every filter set and a cursor builds the full query string', async () => {
	const page: ExpensePage = { items: [sampleExpense], nextCursor: null };
	const calls = stubFetch((url) => (url.startsWith('/api/expenses?') ? jsonResponse(page) : errorResponse(404)));
	const filters: ExpenseHistoryFilters = { query: 'coffee', categoryId: 3, currency: 'USD', from: '2024-01-01', to: '2024-01-31' };

	const result = await ledger.history(filters, 'abc123');

	expect(result).toEqual(page);
	const call = calls.find((entry) => entry.method === 'GET' && entry.url.startsWith('/api/expenses?'));
	expect(call).toBeDefined();
	const params = new URL(call!.url, 'http://localhost').searchParams;
	expect(params.get('query')).toBe('coffee');
	expect(params.get('categoryId')).toBe('3');
	expect(params.get('currency')).toBe('USD');
	expect(params.get('from')).toBe('2024-01-01');
	expect(params.get('to')).toBe('2024-01-31');
	expect(params.get('cursor')).toBe('abc123');
});

test.each([
	{ record: 'currency total', override: { currencies: [{ ...sampleDashboard.currencies[0], fractionDigits: undefined }] } },
	{ record: 'recent expense', override: { recentExpenses: [{ ...sampleExpense, fractionDigits: undefined }] } }
])('dashboard() rejects a $record without currency precision', async ({ override }) => {
	stubFetch((url) => (url === '/api/expenses/dashboard' ? jsonResponse({ ...sampleDashboard, ...override }) : errorResponse(404)));

	await expect(ledger.dashboard()).rejects.toThrow();
});

