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

	get filters(): Readonly<ExpenseHistoryFilters> {
		return this.#applied;
	}

	get appliedCurrency() {
		return this.#applied.currency;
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

	async loadMore() {
		if (this.canLoadMore) await this.#load(this.#cursor);
	}

	async #load(cursor: string | null) {
		const request = ++this.#request;
		this.loading = true;
		this.failed = false;
		if (cursor === null) this.#cursor = null;
		try {
			const page = await ledger.history(this.#applied, cursor);
			if (request !== this.#request) return;
			this.expenses = cursor === null ? page.items : [...this.expenses, ...page.items];
			this.#cursor = page.nextCursor;
		} catch {
			if (request === this.#request) this.failed = true;
		} finally {
			if (request === this.#request) this.loading = false;
		}
	}
}
