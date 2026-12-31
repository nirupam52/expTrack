import type { Expense, ExpenseHistoryFilters } from '../api/types';
import { ledger } from './ledger.svelte';

const emptyFilters: ExpenseHistoryFilters = { query: '', categoryId: null, currency: '', from: '', to: '' };

export class ExpenseHistoryState {
	draft = $state<ExpenseHistoryFilters>({ ...emptyFilters });
	expenses = $state.raw<Expense[]>([]);
	loading = $state(false);
	failed = $state(false);
	#applied = $state.raw<ExpenseHistoryFilters>(emptyFilters);
	#cursor = $state<string | null>(null);
	#request = 0;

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
		const [year, monthNumber] = month.split('-').map(Number);
		const lastDay = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate();
		this.#applied = { ...emptyFilters, categoryId, currency, from: `${month}-01`, to: `${month}-${lastDay}` };
		return this.resume();
	}

	resume() {
		this.leave();
		this.draft = { ...this.#applied };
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
		this.draft = { ...emptyFilters };
	}

	apply() {
		this.draft.currency = this.draft.currency.trim().toUpperCase();
		this.#applied = { ...this.draft, query: this.draft.query.trim() };
		return this.reload();
	}

	clear() {
		this.#applied = emptyFilters;
		this.draft = { ...emptyFilters };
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
		if (cursor === null) {
			this.#cursor = null;
			this.expenses = [];
		}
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
