import type { Expense, ExpenseHistoryFilters } from '../api/types';
import { ledger } from './ledger.svelte';

const emptyFilters: ExpenseHistoryFilters = { query: '', categoryId: null, currency: '', from: '', to: '' };

function monthRange(month: string) {
	const [year, monthNumber] = month.split('-').map(Number);
	const lastDay = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate();
	return { from: `${month}-01`, to: `${month}-${lastDay}` };
}

export class ExpenseHistoryState {
	draft = $state({ query: '' });
	expenses = $state.raw<Expense[]>([]);
	loading = $state(false);
	failed = $state(false);
	#applied = $state.raw<ExpenseHistoryFilters>(emptyFilters);
	#cursor = $state<string | null>(null);
	#request = 0;
	#pages = 0;

	get filters(): Readonly<ExpenseHistoryFilters> {
		return this.#applied;
	}

	matchesScope(expense: Expense) {
		const { categoryId, currency, from, to } = this.#applied;
		return (categoryId === null || categoryId === expense.categoryId) &&
			(!currency || currency === expense.currency) &&
			(!from || from <= expense.date) && (!to || to >= expense.date);
	}

	get hasFilters() {
		const { query, categoryId, currency, from, to } = this.#applied;
		return Boolean(query || categoryId !== null || currency || from || to);
	}

	get canLoadMore() {
		return this.#cursor !== null && !this.loading && !this.failed;
	}

	open() {
		this.#applied = emptyFilters;
		return this.resume();
	}

	drillDown(categoryId: number, month: string, currency: string) {
		this.#applied = { ...emptyFilters, categoryId, currency, ...monthRange(month) };
		return this.resume();
	}

	resume() {
		this.leave();
		this.draft.query = this.#applied.query;
		return this.reload();
	}

	leave() {
		this.#request++;
		this.#cursor = null;
		this.#pages = 0;
		this.expenses = [];
		this.loading = false;
		this.failed = false;
	}

	release() {
		this.leave();
		this.#applied = emptyFilters;
		this.draft.query = '';
	}

	apply() {
		this.draft.query = this.draft.query.trim();
		return this.#apply({ query: this.draft.query });
	}

	setCategory(categoryId: number | null) {
		return this.#apply({ categoryId });
	}

	setCurrency(currency: string) {
		return this.#apply({ currency: currency.trim().toUpperCase() });
	}

	setMonth(offset: 0 | -1, now = new Date()) {
		const month = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + offset, 1));
		return this.#apply(monthRange(month.toISOString().slice(0, 7)));
	}

	setDates(from: string, to: string) {
		if ((from || to) && (!from || !to || from > to)) return;
		return this.#apply({ from, to });
	}

	clear() {
		this.draft.query = '';
		return this.#apply(emptyFilters);
	}

	#apply(changes: Partial<ExpenseHistoryFilters>) {
		this.#applied = { ...this.#applied, ...changes };
		this.expenses = [];
		return this.reload();
	}

	reload() {
		return this.#load(null);
	}

	async refreshAround(expense: Expense): Promise<boolean | undefined> {
		const request = ++this.#request;
		const filters = this.#applied;
		const pageCount = Math.max(1, this.#pages);
		const matchesScope = this.matchesScope(expense);
		let items: Expense[] = [];
		let cursor: string | null = null;
		let pages = 0;
		let found = false;
		this.loading = true;
		this.failed = false;

		try {
			do {
				const page = await ledger.history(filters, cursor);
				if (request !== this.#request) return;
				if (pages === 0) items = page.items;
				else items = [...items, ...page.items];
				pages++;
				cursor = page.nextCursor;
				found ||= page.items.some((row) => row.id === expense.id);
			} while (cursor && (pages < pageCount ||
				(matchesScope && !found && (items.at(-1)?.date ?? expense.date) >= expense.date)));
			this.expenses = items;
			this.#cursor = cursor;
			this.#pages = pages;
			return found;
		} catch {
			if (request === this.#request) this.failed = true;
		} finally {
			if (request === this.#request) this.loading = false;
		}
	}

	async loadMore() {
		if (this.canLoadMore) await this.#load(this.#cursor);
	}

	async #load(cursor: string | null) {
		const request = ++this.#request;
		this.loading = true;
		this.failed = false;
		if (cursor === null) {
			this.#cursor = null;
			this.expenses = [];
		}
		try {
			const page = await ledger.history(this.#applied, cursor);
			if (request !== this.#request) return;
			this.expenses = cursor === null ? page.items : [...this.expenses, ...page.items];
			this.#cursor = page.nextCursor;
			this.#pages = cursor === null ? 1 : this.#pages + 1;
		} catch {
			if (request === this.#request) this.failed = true;
		} finally {
			if (request === this.#request) this.loading = false;
		}
	}
}
