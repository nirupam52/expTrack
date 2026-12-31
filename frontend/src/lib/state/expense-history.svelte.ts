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
	refreshing = $state(false);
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
		return this.#open(emptyFilters);
	}

	drillDown(categoryId: number, month: string, currency: string) {
		return this.#open({ ...emptyFilters, categoryId, currency, ...monthRange(month) });
	}

	#open(filters: ExpenseHistoryFilters) {
		this.#applied = filters;
		this.draft.query = filters.query;
		return this.reload();
	}

	#clearResults() {
		this.#cursor = null;
		this.#pages = 0;
		this.expenses = [];
	}

	leave() {
		this.#request++;
		this.#clearResults();
		this.loading = false;
		this.refreshing = false;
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
		return this.reload();
	}

	reload() {
		return this.#load(null);
	}

	async refresh() {
		if (this.#pages || this.loading) return this.#load(null, true);
	}

	async loadMore() {
		if (this.canLoadMore) await this.#load(this.#cursor);
	}

	async #load(cursor: string | null, refresh = false) {
		const request = ++this.#request;
		const current = () => request === this.#request;
		const filters = this.#applied;
		const append = cursor !== null;
		const limit = refresh ? Math.max(1, this.#pages) : 1;
		let pages = 0;
		let items: Expense[] = [];
		this.loading = true;
		this.refreshing = refresh;
		this.failed = false;
		if (!append && !refresh) this.#clearResults();

		try {
			do {
				const page = await ledger.history(filters, cursor);
				if (!current()) return;
				if (pages === 0) items = page.items;
				else items.push(...page.items);
				pages++;
				cursor = page.nextCursor;
			} while (cursor !== null && pages < limit);
			this.expenses = append ? [...this.expenses, ...items] : items;
			this.#cursor = cursor;
			this.#pages = append ? this.#pages + 1 : pages;
		} catch {
			if (!current()) return;
			if (refresh) this.#clearResults();
			this.failed = true;
		} finally {
			if (current()) {
				this.loading = false;
				this.refreshing = false;
			}
		}
		return current;
	}
}
