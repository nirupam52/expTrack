import { afterEach, expect, test, vi } from 'vitest';
import type { Expense } from '../api/types';
import { errorResponse, jsonResponse, stubFetch } from '../testing/fetch-stub';
import { reconcileExpenseDeletion } from './expense-delete';

const expense: Expense = {
	id: 40, date: '2026-10-15', title: 'Pharmacy', amountMinor: '1899',
	currency: 'USD', fractionDigits: 2, categoryId: 3, note: null
};

const list = '/api/expenses';

afterEach(() => {
	vi.unstubAllGlobals();
});

test('finds the exact ID beyond newer entries and a page ending on the same date', async () => {
	const calls = stubFetch((url) => {
		switch (url) {
			case list:
				return jsonResponse({ items: [{ ...expense, id: 44, date: '2026-10-16' }], nextCursor: 'newer' });
			case `${list}?cursor=newer`:
				return jsonResponse({ items: [{ ...expense, id: 41 }], nextCursor: 'same-date' });
			case `${list}?cursor=same-date`:
				return jsonResponse({ items: [expense], nextCursor: 'older' });
			default:
				throw new Error(`Unexpected URL: ${url}`);
		}
	});

	await expect(reconcileExpenseDeletion(expense)).resolves.toBe('present');
	expect(calls.map(({ url }) => url)).toEqual([list, `${list}?cursor=newer`, `${list}?cursor=same-date`]);
});

test('stops after passing the target date without treating a lookalike as the same expense', async () => {
	const calls = stubFetch(() => jsonResponse({
		items: [{ ...expense, id: 41 }, { ...expense, id: 39, date: '2026-10-14' }],
		nextCursor: 'older'
	}));

	await expect(reconcileExpenseDeletion(expense)).resolves.toBe('unknown');
	expect(calls.map(({ url }) => url)).toEqual([list]);
});

test.each([
	{ outcome: 'empty', nextPage: () => jsonResponse({ items: [], nextCursor: null }) },
	{ outcome: 'failed', nextPage: () => errorResponse(503) }
])('does not infer deletion when a later page is $outcome', async ({ nextPage }) => {
	const calls = stubFetch((url) => url === list
		? jsonResponse({ items: [{ ...expense, id: 41 }], nextCursor: 'next' })
		: nextPage());

	await expect(reconcileExpenseDeletion(expense)).resolves.toBe('unknown');
	expect(calls.map(({ url }) => url)).toEqual([list, `${list}?cursor=next`]);
});
