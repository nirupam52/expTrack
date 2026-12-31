import { afterEach, expect, test, vi } from 'vitest';
import type { Expense } from '../api/types';
import { errorResponse, jsonResponse, stubFetch } from '../testing/fetch-stub';
import { ExpenseHistoryState } from './expense-history.svelte';

const market: Expense = {
	id: 1, title: 'Market', amountMinor: '3000', categoryId: 1,
	date: '2026-08-10', currency: 'USD', fractionDigits: 2, note: null
};
const train = { ...market, id: 2, title: 'Train', categoryId: 2 };

afterEach(() => vi.unstubAllGlobals());

test.each(['success', 'failure'])('ignores a late %s while newer results are pending', async (outcome) => {
	const old = Promise.withResolvers<unknown>();
	const current = Promise.withResolvers<unknown>();
	stubFetch((url) => url.endsWith('query=Market') ? old.promise : current.promise);
	const history = new ExpenseHistoryState();
	history.draft.query = 'Market';
	const oldLoad = history.apply();
	history.draft.query = 'Train';
	const currentLoad = history.apply();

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
	history.draft.query = 'Market';
	await history.apply();
	const append = history.loadMore();
	expect(history.expenses).toEqual([market]);
	await append;
	expect(history.expenses).toEqual([market]);
	expect(history.failed).toBe(true);
	expect(history.canLoadMore).toBe(false);

	await history.reload();
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market');
	expect(history.failed).toBe(false);
	expect(history.expenses).toEqual([market]);
	expect(history.canLoadMore).toBe(true);
});

test.each(['apply', 'clear', 'reload'] as const)('removes old results during a replacement with %s', async (operation) => {
	const replacement = Promise.withResolvers<unknown>();
	let loaded = false;
	stubFetch(() => loaded ? replacement.promise : jsonResponse({ items: [market], nextCursor: 'older-page' }));
	const history = new ExpenseHistoryState();
	await history.open();
	expect(history.expenses).toEqual([market]);

	loaded = true;
	history.draft.query = 'Train';
	const pending = history[operation]();
	expect(history.expenses).toEqual([]);
	expect(history.canLoadMore).toBe(false);
	replacement.resolve(errorResponse(500));
	await pending;
	expect(history.expenses).toEqual([]);
	expect(history.failed).toBe(true);
});

test('refreshes the applied results even if an old append is in flight', async () => {
	const oldAppend = Promise.withResolvers<unknown>();
	let deleted = false;
	const calls = stubFetch((url) => url.includes('cursor=')
		? oldAppend.promise
		: jsonResponse(deleted ? { items: [], nextCursor: null } : { items: [market], nextCursor: 'older-page' }));
	const history = new ExpenseHistoryState();
	history.draft.query = 'Market';
	await history.apply();
	const append = history.loadMore();

	deleted = true;
	history.draft.query = 'unapplied';
	await history.reload();
	oldAppend.resolve(jsonResponse({ items: [train], nextCursor: 'stale-page' }));
	await append;

	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market');
	expect(history.expenses).toEqual([]);
	expect(history.canLoadMore).toBe(false);
});

test('drills into the inclusive leap month and starts unfiltered on normal entry', async () => {
	const calls = stubFetch(() => jsonResponse({ items: [market], nextCursor: 'older-page' }));
	const history = new ExpenseHistoryState();
	await history.drillDown(1, '2024-02', 'USD');
	expect(calls.at(-1)?.url).toBe('/api/expenses?categoryId=1&currency=USD&from=2024-02-01&to=2024-02-29');

	history.draft.query = ' Market ';
	await history.apply();
	await history.setCurrency(' eur ');
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market&categoryId=1&currency=EUR&from=2024-02-01&to=2024-02-29');

	history.draft.query = 'unapplied';
	await history.refresh();
	expect(history.draft.query).toBe('unapplied');
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market&categoryId=1&currency=EUR&from=2024-02-01&to=2024-02-29');

	await history.open();
	expect(calls.at(-1)?.url).toBe('/api/expenses');
	expect(history.draft.query).toBe('');
	expect(history.filters.currency).toBe('');
});

test('refreshes only the loaded window and retries from page one on failure', async () => {
	const history = new ExpenseHistoryState();
	let failSecondPage = false;
	const calls = stubFetch((url) => {
		const page = Number(new URL(url, 'http://localhost').searchParams.get('cursor') ?? 0) + 1;
		if (failSecondPage && page === 2) return errorResponse(500);
		return jsonResponse({ items: [{ ...market, id: page }], nextCursor: String(page) });
	});
	await history.open();
	await history.loadMore();
	await history.loadMore();
	const start = calls.length;
	await history.refresh();
	expect(calls.slice(start).map(({ url }) => url)).toEqual([
		'/api/expenses', '/api/expenses?cursor=1', '/api/expenses?cursor=2'
	]);
	expect(history.expenses.map(({ id }) => id)).toEqual([1, 2, 3]);
	expect(history.canLoadMore).toBe(true);

	failSecondPage = true;
	await history.refresh();
	expect(history.failed).toBe(true);
	expect(history.expenses).toEqual([]);
	await history.reload();
	expect(calls.at(-1)?.url).toBe('/api/expenses');
	expect(history.expenses.map(({ id }) => id)).toEqual([1]);

	history.leave();
	const afterLeave = calls.length;
	await history.refresh();
	expect(calls).toHaveLength(afterLeave);
});

test.each(['page one', 'append', 'refresh'] as const)('a mutation refresh supersedes a pending %s', async (kind) => {
	const previous = Promise.withResolvers<unknown>();
	const history = new ExpenseHistoryState();
	let hold = kind === 'page one';
	const calls = stubFetch(() => {
		if (hold) {
			hold = false;
			return previous.promise;
		}
		return jsonResponse({ items: [train], nextCursor: 'older-page' });
	});
	let pending;
	if (kind === 'page one') pending = history.open();
	else {
		await history.open();
		hold = true;
		pending = kind === 'append' ? history.loadMore() : history.refresh();
	}
	const start = calls.length;
	await history.refresh();
	expect(calls.slice(start).map(({ url }) => url)).toEqual(['/api/expenses']);
	previous.resolve(jsonResponse({ items: [market], nextCursor: 'stale-page' }));
	await pending;
	expect(history.expenses).toEqual([train]);
	await history.loadMore();
	expect(calls.at(-1)?.url).toBe('/api/expenses?cursor=older-page');
});

test('chip changes preserve the applied search without submitting the draft', async () => {
	const calls = stubFetch(() => jsonResponse({ items: [], nextCursor: null }));
	const history = new ExpenseHistoryState();
	history.draft.query = ' Market ';
	await history.apply();

	history.draft.query = 'Train';
	await history.setCategory(2);
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market&categoryId=2');
	await history.setCurrency(' eur ');
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Market&categoryId=2&currency=EUR');

	await history.apply();
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Train&categoryId=2&currency=EUR');
	await history.setCategory(null);
	expect(calls.at(-1)?.url).toBe('/api/expenses?query=Train&currency=EUR');

	await history.clear();
	expect(calls.at(-1)?.url).toBe('/api/expenses');
	expect(history.draft.query).toBe('');
});

test('uses inclusive UTC month bounds across the year boundary and validates custom ranges', async () => {
	const calls = stubFetch(() => jsonResponse({ items: [], nextCursor: null }));
	const history = new ExpenseHistoryState();
	const now = new Date('2027-01-01T00:30:00Z');

	await history.setMonth(0, now);
	expect(calls.at(-1)?.url).toBe('/api/expenses?from=2027-01-01&to=2027-01-31');
	await history.setMonth(-1, now);
	expect(calls.at(-1)?.url).toBe('/api/expenses?from=2026-12-01&to=2026-12-31');

	await history.setDates('2027-01-17', '2027-01-01');
	await history.setDates('2027-01-01', '');
	expect(calls).toHaveLength(2);

	await history.setDates('2027-01-17', '2027-01-17');
	expect(calls.at(-1)?.url).toBe('/api/expenses?from=2027-01-17&to=2027-01-17');
	await history.setDates('', '');
	expect(calls.at(-1)?.url).toBe('/api/expenses');
});

test('a released session cannot populate the next session with late rows or filters', async () => {
	const previous = Promise.withResolvers<unknown>();
	const calls = stubFetch((url) => url.includes('currency=USD')
		? previous.promise
		: jsonResponse({ items: [train], nextCursor: null }));
	const history = new ExpenseHistoryState();
	const pending = history.drillDown(1, '2026-08', 'USD');
	history.release();

	expect(history.filters.categoryId).toBeNull();
	expect(history.filters.currency).toBe('');
	expect(history.expenses).toEqual([]);
	await history.open();
	previous.resolve(jsonResponse({ items: [market], nextCursor: 'old-page' }));
	await pending;

	expect(calls.at(-1)?.url).toBe('/api/expenses');
	expect(history.expenses).toEqual([train]);
	expect(history.canLoadMore).toBe(false);
});
