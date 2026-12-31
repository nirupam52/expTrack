<script lang="ts">
	import type { Expense } from '$lib/api/types';
	import { formatCurrency } from '$lib/utils/format-currency';
	import { ledger } from '$lib/state/ledger.svelte';
	import type { ExpenseHistoryState } from '$lib/state/expense-history.svelte';

	let { history, onEdit, onDelete }: {
		history: ExpenseHistoryState;
		onEdit: (expense: Expense) => void;
		onDelete: (expense: Expense) => Promise<boolean>;
	} = $props();
	let confirming = $state<Expense | null>(null);
	let deleting = $state(false);
	let deleteDialog = $state<HTMLDialogElement>();
	let categoryNames = $derived(new Map(ledger.categories.map((category) => [category.id, category.name])));

	$effect(() => {
		if (!deleteDialog) return;
		if (confirming && !deleteDialog.open) deleteDialog.showModal();
		if (!confirming && deleteDialog.open) deleteDialog.close();
	});

	function applyFilters(event: SubmitEvent) {
		event.preventDefault();
		void history.apply();
	}

	async function confirmDelete() {
		if (!confirming) return;
		deleting = true;
		try {
			if (await onDelete(confirming)) {
				confirming = null;
				void history.reload();
			}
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
		<p>{history.appliedCurrency ? `${history.appliedCurrency} - ` : ''}{history.expenses.length} shown</p>
	</div>
	<form class="history-filters" onsubmit={applyFilters}>
		<label class="field search-field">Search title or note<input bind:value={history.draft.query} maxlength="500" placeholder="Coffee, train fare…" /></label>
		<div class="filter-pair">
			<label class="field">Category<select bind:value={history.draft.categoryId}><option value={null}>All categories</option>{#each ledger.categories as item (item.id)}<option value={item.id}>{item.name}</option>{/each}</select></label>
			<label class="field">Currency<input bind:value={history.draft.currency} autocapitalize="characters" placeholder="USD" /></label>
			<label class="field">From<input bind:value={history.draft.from} type="date" max={history.draft.to || undefined} /></label>
			<label class="field">To<input bind:value={history.draft.to} type="date" min={history.draft.from || undefined} /></label>
		</div>
		<div class="filter-actions"><button class="primary" disabled={history.loading}>Apply filters</button>{#if history.hasFilters}<button class="quiet" type="button" onclick={() => void history.clear()}>Clear filters</button>{/if}</div>
	</form>
	{#if history.failed}<div class="history-message"><p class="error" role="alert">Could not load your expense history. Please try again.</p><button class="quiet" onclick={() => void history.reload()}>Retry</button></div>{/if}
	{#if history.expenses.length}<ul>{#each history.expenses as expense (expense.id)}<li class="expense-row"><div><strong>{expense.title}</strong><span>{categoryNames.get(expense.categoryId) ?? 'Unknown category'} · {expense.date}{#if expense.note} · {expense.note}{/if}</span></div><div class="expense-actions"><b>{formatCurrency(expense)}</b><button class="quiet" onclick={() => onEdit(expense)}>Edit</button><button class="danger" onclick={() => confirming = expense}>Delete</button></div></li>{/each}</ul>
	{:else if !history.loading && !history.failed}<p class="empty">No expenses match these filters.</p>{/if}
	{#if history.loading}<p class="status">Loading expenses…</p>{/if}
	{#if history.canLoadMore}<button class="load-more" onclick={() => void history.loadMore()}>Load more</button>{/if}
</section>

<dialog bind:this={deleteDialog} oncancel={cancelDelete} aria-labelledby="delete-title">
	{#if confirming}<h2 id="delete-title">Delete “{confirming.title}”?</h2><p>This permanently removes the expense. It cannot be undone.</p><div class="dialog-actions"><button class="quiet" onclick={() => confirming = null} disabled={deleting}>Cancel</button><button class="danger destructive" onclick={confirmDelete} disabled={deleting}>{deleting ? 'Deleting…' : 'Delete expense'}</button></div>{/if}
</dialog>
