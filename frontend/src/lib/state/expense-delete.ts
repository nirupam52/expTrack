import type { Expense, ExpenseHistoryFilters } from '../api/types';
import { ledger } from './ledger.svelte';

const filters: ExpenseHistoryFilters = { query: '', categoryId: null, currency: '', from: '', to: '' };

/** Only a positive ID match proves anything after an unconfirmed DELETE. */
export async function reconcileExpenseDeletion(expense: Pick<Expense, 'id' | 'date'>): Promise<'present' | 'unknown'> {
	let cursor: string | null = null;
	try {
		do {
			const { items, nextCursor } = await ledger.history(filters, cursor);
			if (items.some(({ id }) => id === expense.id)) return 'present';
			// History sorts by date DESC, then ID DESC. An equal date can span pages.
			const oldest = items.at(-1);
			if (oldest && oldest.date < expense.date) break;
			cursor = nextCursor;
		} while (cursor !== null);
	} catch {
		return 'unknown';
	}
	return 'unknown';
}
