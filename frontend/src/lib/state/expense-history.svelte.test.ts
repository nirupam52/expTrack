import { afterEach, expect, test, vi } from 'vitest';
import type { Expense, ExpenseHistoryFilters } from '../api/types';
import { errorResponse, jsonResponse, stubFetch } from '../testing/fetch-stub';
import { ExpenseHistoryState } from './expense-history.svelte';

const market: Expense = {
	id: 1, title: 'Market', amountMinor: '3000', categoryId: 1,
	date: '2026-08-10', currency: 'USD', fractionDigits: 2, note: null
};
const train = { ...market, id: 2, title: 'Train', categoryId: 2 };
const filters: ExpenseHistoryFilters = { query: 'Market', categoryId: null, currency: '', from: '', to: '' };

afterEach(() => vi.unstubAllGlobals());

test.each(['success', 'failure'])('ignores a late %s while newer results are pending', async (outcome) => {
	const old = Promise.withResolvers<unknown>();
	const current = Promise.withResolvers<unknown>();
	stubFetch((url) => url.endsWith('query=Market') ? old.promise : current.promise);
	const history = new ExpenseHistoryState();
	const oldLoad = history.reload(filters);
	const currentLoad = history.reload({ ...filters, query: 'Train' });

	if (outcome === 'success') old.resolve(jsonResponse({ items: [market], nextCursor: 'old-page' }));
	else old.reject(new Error('connection lost'));
	await oldLoad;
	expect(history.expenses).toEqual([]);
	expect(history.failed).toBe(false);
	expect(history.loading).toBe(true);
	current.resolve(jsonResponse({ items: [train], nextCursor: null }));
	await currentLoad;
	expect(history.expenses).toEqual([train]);
	expect(history.loading).toBe(false);
});

test('retries a failed append from page one', async () => {
	const calls = stubFetch((url) => url.includes('cursor=')
		? errorResponse(500)
		: jsonResponse({ items: [market], nextCursor: 'older-page' }));
	const history = new ExpenseHistoryState();
	await history.reload(filters);
	await history.loadMore(filters);
	expect(history.failed).toBe(true);
	expect(history.canLoadMore).toBe(false);

	await history.reload(filters);
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market');
	expect(history.failed).toBe(false);
	expect(history.expenses).toEqual([market]);
	expect(history.canLoadMore).toBe(true);
});

test('refreshes the applied results even if an old append is in flight', async () => {
	const oldAppend = Promise.withResolvers<unknown>();
	let deleted = false;
	const calls = stubFetch((url) => url.includes('cursor=')
		? oldAppend.promise
		: jsonResponse(deleted ? { items: [], nextCursor: null } : { items: [market], nextCursor: 'older-page' }));
	const history = new ExpenseHistoryState();
	await history.reload(filters);
	const append = history.loadMore(filters);

	deleted = true;
	await history.reload(filters);
	oldAppend.resolve(jsonResponse({ items: [train], nextCursor: 'stale-page' }));
	await append;

	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market');
	expect(history.expenses).toEqual([]);
	expect(history.canLoadMore).toBe(false);
});
