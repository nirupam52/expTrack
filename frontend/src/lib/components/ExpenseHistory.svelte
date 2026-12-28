<script lang="ts">
	import { untrack } from 'svelte';
	import type { Expense, ExpenseHistoryFilters } from '$lib/api/types';
	import { formatCurrency } from '$lib/utils/format-currency';
	import { ledger } from '$lib/state/ledger.svelte';
	import { ExpenseHistoryState } from '$lib/state/expense-history.svelte';

	let { initialFilters, reloadVersion, onEdit, onDelete, onFiltersChange }: {
		initialFilters: ExpenseHistoryFilters;
		reloadVersion: number;
		onEdit: (expense: Expense) => void;
		onDelete: (expense: Expense) => Promise<boolean>;
		onFiltersChange: (filters: ExpenseHistoryFilters) => void;
	} = $props();

	const filters = untrack(() => ({ ...initialFilters }));
	let query = $state(filters.query);
	let categoryId = $state<number | null>(filters.categoryId);
	let currency = $state(filters.currency);
	let from = $state(filters.from);
	let to = $state(filters.to);
	let applied = $state<ExpenseHistoryFilters>(filters);
	const history = new ExpenseHistoryState();
	let confirming = $state<Expense | null>(null);
	let deleting = $state(false);
	let deleteDialog = $state<HTMLDialogElement>();
	let categoryNames = $derived(new Map(ledger.categories.map((category) => [category.id, category.name])));
	let filtersActive = $derived(applied.query.length > 0 || applied.categoryId !== null || applied.currency.length > 0 || applied.from.length > 0 || applied.to.length > 0);

	$effect(() => {
		reloadVersion;
		void untrack(() => history.reload(applied));
	});

	$effect(() => {
		if (!deleteDialog) return;
		if (confirming && !deleteDialog.open) deleteDialog.showModal();
		if (!confirming && deleteDialog.open) deleteDialog.close();
	});

	function applyFilters(event: SubmitEvent) {
		event.preventDefault();
		currency = currency.trim().toUpperCase();
		applied = { query: query.trim(), categoryId, currency, from, to };
		onFiltersChange(applied);
		void history.reload(applied);
	}

	function clearFilters() {
		query = '';
		categoryId = null;
		currency = '';
		from = '';
		to = '';
		applied = { query: '', categoryId: null, currency: '', from: '', to: '' };
		onFiltersChange(applied);
		void history.reload(applied);
	}

	async function confirmDelete() {
		if (!confirming) return;
		deleting = true;
		try {
			if (await onDelete(confirming)) confirming = null;
		} finally {
			deleting = false;
		}
	}

	function cancelDelete(event: Event) {
		if (deleting) event.preventDefault();
		else confirming = null;
	}
</script>

<section class="history" aria-labelledby="history-title">
	<div class="heading">
		<div><p class="eyebrow">Your ledger</p><h2 id="history-title">Expense history</h2></div>
		<p>{applied.currency ? `${applied.currency} - ` : ''}{history.expenses.length} shown</p>
	</div>
	<form class="history-filters" onsubmit={applyFilters}>
		<label class="field search-field">Search title or note<input bind:value={query} maxlength="500" placeholder="Coffee, train fare…" /></label>
		<div class="filter-pair">
		<label class="field">Category<select bind:value={categoryId}><option value={null}>All categories</option>{#each ledger.categories as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select></label>
			<label class="field">Currency<input bind:value={currency} autocapitalize="characters" placeholder="USD" /></label>
			<label class="field">From<input bind:value={from} type="date" max={to || undefined} /></label>
			<label class="field">To<input bind:value={to} type="date" min={from || undefined} /></label>
		</div>
		<div class="filter-actions"><button class="primary" disabled={history.loading}>Apply filters</button>{#if filtersActive}<button class="quiet" type="button" onclick={clearFilters}>Clear filters</button>{/if}</div>
	</form>
	{#if history.failed}<div class="history-message"><p class="error" role="alert">Could not load your expense history. Please try again.</p><button class="quiet" onclick={() => void history.reload(applied)}>Retry</button></div>
	{:else if history.expenses.length === 0 && !history.loading}<p class="empty">No expenses match these filters.</p>
	{:else}<ul>{#each history.expenses as expense (expense.id)}<li class="expense-row"><div><strong>{expense.title}</strong><span>{categoryNames.get(expense.categoryId) ?? 'Unknown category'} · {expense.date}{#if expense.note} · {expense.note}{/if}</span></div><div class="expense-actions"><b>{formatCurrency(expense)}</b><button class="quiet" onclick={() => onEdit(expense)}>Edit</button><button class="danger" onclick={() => confirming = expense}>Delete</button></div></li>{/each}</ul>{/if}
	{#if history.loading}<p class="status">Loading expenses…</p>{/if}
	{#if history.canLoadMore}<button class="load-more" onclick={() => void history.loadMore(applied)}>Load more</button>{/if}
</section>

<dialog bind:this={deleteDialog} oncancel={cancelDelete} aria-labelledby="delete-title">
	{#if confirming}<h2 id="delete-title">Delete “{confirming.title}”?</h2><p>This permanently removes the expense. It cannot be undone.</p><div class="dialog-actions"><button class="quiet" onclick={() => confirming = null} disabled={deleting}>Cancel</button><button class="danger destructive" onclick={confirmDelete} disabled={deleting}>{deleting ? 'Deleting…' : 'Delete expense'}</button></div>{/if}
</dialog>
