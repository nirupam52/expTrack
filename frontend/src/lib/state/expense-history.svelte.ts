import type { Expense, ExpenseHistoryFilters } from '../api/types';
import { ledger } from './ledger.svelte';

export class ExpenseHistoryState {
	expenses = $state.raw<Expense[]>([]);
	loading = $state(false);
	failed = $state(false);
	#cursor = $state<string | null>(null);
	#request = 0;

	get canLoadMore() {
		return this.#cursor !== null && !this.loading && !this.failed;
	}

	reload(filters: ExpenseHistoryFilters) {
		return this.#load(filters, null);
	}

	async loadMore(filters: ExpenseHistoryFilters) {
		if (this.canLoadMore) await this.#load(filters, this.#cursor);
	}

	async #load(filters: ExpenseHistoryFilters, cursor: string | null) {
		const request = ++this.#request;
		this.loading = true;
		this.failed = false;
		if (cursor === null) this.#cursor = null;
		try {
			const page = await ledger.history(filters, cursor);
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
