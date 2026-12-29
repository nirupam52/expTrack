<script lang="ts">
	import type { Expense } from '$lib/api/types';
	import { formatCurrency } from '$lib/utils/format-currency';
	import { ledger } from '$lib/state/ledger.svelte';
	import type { ExpenseHistoryState } from '$lib/state/expense-history.svelte';

	type Picker = 'Dates' | 'Category' | 'Currency';
	let { history, title = 'History', onBack, onEdit, onDelete }: {
		history: ExpenseHistoryState;
		title?: string;
		onBack?: () => void;
		onEdit: (expense: Expense, trigger: HTMLButtonElement) => void;
		onDelete: (expense: Expense) => Promise<boolean>;
	} = $props();

	const day = new Intl.DateTimeFormat('en-US', { weekday: 'short', month: 'short', day: 'numeric', timeZone: 'UTC' });
	const range = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' });
	const month = new Intl.DateTimeFormat('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' });

	let picker = $state<Picker | null>(null);
	let pickerDialog = $state<HTMLDialogElement>();
	let custom = $state(false);
	let from = $state('');
	let to = $state('');
	let currency = $state('');
	let currentMonth = $state(new Date());
	let confirming = $state<Expense | null>(null);
	let deleting = $state(false);
	let deleteDialog = $state<HTMLDialogElement>();
	let categoryNames = $derived(new Map(ledger.categories.map((category) => [category.id, category.name])));
	let filters = $derived(history.filters);
	let knownCurrencies = $derived([...new Set(history.expenses.map((expense) => expense.currency))].sort());
	let datesLabel = $derived(filters.from && filters.to ? range.formatRange(new Date(filters.from), new Date(filters.to)) : 'Dates: All time');
	let groups = $derived.by(() => {
		const days: { date: string; expenses: Expense[] }[] = [];
		for (const expense of history.expenses) {
			const previous = days.at(-1);
			if (previous?.date === expense.date) previous.expenses.push(expense);
			else days.push({ date: expense.date, expenses: [expense] });
		}
		return days;
	});

	$effect(() => {
		if (!pickerDialog) return;
		if (picker && !pickerDialog.open) pickerDialog.showModal();
		if (!picker && pickerDialog.open) pickerDialog.close();
	});

	$effect(() => {
		if (!deleteDialog) return;
		if (confirming && !deleteDialog.open) deleteDialog.showModal();
		if (!confirming && deleteDialog.open) deleteDialog.close();
	});

	function openPicker(next: Picker) {
		custom = false;
		from = filters.from;
		to = filters.to;
		currency = filters.currency;
		currentMonth = new Date();
		picker = next;
	}

	function choose(action: () => void) {
		action();
		picker = null;
	}

	function clearChip(event: MouseEvent & { currentTarget: HTMLButtonElement }, action: () => void) {
		if (event.currentTarget.previousElementSibling instanceof HTMLButtonElement) {
			event.currentTarget.previousElementSibling.focus();
		}
		action();
	}

	function applySearch(event: SubmitEvent) {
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
	{#if onBack}<button type="button" class="quiet" aria-label="Back to Overview" onclick={onBack}><span aria-hidden="true">‹ </span>Overview</button>{/if}
	<h2 id="history-title" tabindex="-1">{title}</h2>
	<form class="ledger-search" role="search" onsubmit={applySearch}>
		<input aria-label="Search title or note" type="search" enterkeyhint="search" bind:value={history.draft.query} maxlength="500" placeholder="Search title or note" />
		<button class="primary" type="submit">Search</button>
	</form>
	<div class="ledger-filters" aria-label="History filters" role="group">
		<div class="chip" class:applied={Boolean(filters.from)}>
			<button type="button" aria-label={`Dates: ${filters.from ? datesLabel : 'All time'}`} aria-haspopup="dialog" onclick={() => openPicker('Dates')}>
				{datesLabel}{#if !filters.from} <span aria-hidden="true">▾</span>{/if}
			</button>
			{#if filters.from}<button type="button" class="remove-chip" aria-label="Clear date filter" onclick={(event) => clearChip(event, () => void history.setDates('', ''))}>×</button>{/if}
		</div>
		<div class="chip" class:applied={filters.categoryId !== null}>
			<button type="button" aria-haspopup="dialog" onclick={() => openPicker('Category')}>
				{#if filters.categoryId !== null}{categoryNames.get(filters.categoryId) ?? 'Unknown category'}{:else}All categories <span aria-hidden="true">▾</span>{/if}
			</button>
			{#if filters.categoryId !== null}<button type="button" class="remove-chip" aria-label="Clear category filter" onclick={(event) => clearChip(event, () => void history.setCategory(null))}>×</button>{/if}
		</div>
		<div class="chip" class:applied={Boolean(filters.currency)}>
			<button type="button" aria-haspopup="dialog" onclick={() => openPicker('Currency')}>
				{#if filters.currency}{filters.currency}{:else}All currencies <span aria-hidden="true">▾</span>{/if}
			</button>
			{#if filters.currency}<button type="button" class="remove-chip" aria-label="Clear currency filter" onclick={(event) => clearChip(event, () => void history.setCurrency(''))}>×</button>{/if}
		</div>
		{#if history.hasFilters}<button class="quiet" type="button" onclick={() => void history.clear()}>Clear filters</button>{/if}
	</div>
	{#if history.failed}
		<div class="history-message"><p class="error" role="alert">Could not load your expense history. Please try again.</p><button class="quiet" onclick={() => void history.reload()}>Retry</button></div>
	{:else if !groups.length && !history.loading}
		<p class="empty">{history.hasFilters ? 'No expenses match these filters.' : 'No expenses yet.'}</p>
	{/if}
	{#each groups as group (group.date)}
		<h3><time datetime={group.date}>{day.format(new Date(group.date))}</time></h3>
		<ul class="row-list">
			{#each group.expenses as expense (expense.id)}
				{@const name = categoryNames.get(expense.categoryId) ?? 'Unknown category'}
				<li class="ledger-row">
					<button class="row-edit" type="button" data-expense-id={expense.id} onclick={(event) => onEdit(expense, event.currentTarget)}>
						<span class="badge" aria-hidden="true">{name.slice(0, 2).toUpperCase()}</span>
						<span class="row-copy"><strong>{expense.title}</strong><span class="metadata">{name}{#if expense.note} · {expense.note}{/if}</span></span>
						<b>{formatCurrency(expense)}</b><span class="chevron" aria-hidden="true">›</span>
					</button>
					<button class="danger" type="button" onclick={() => confirming = expense}>Delete</button>
				</li>
			{/each}
		</ul>
	{/each}
	{#if history.loading}<p class="loading" role="status">Loading expenses…</p>{/if}
	{#if history.canLoadMore}<button class="load-more" onclick={() => void history.loadMore()}>Load more</button>{/if}
</section>

<dialog class="picker" bind:this={pickerDialog} oncancel={(event) => { event.preventDefault(); picker = null; }} aria-labelledby="history-picker-title">
	{#if picker}
		<div class="picker-heading"><h2 id="history-picker-title">{picker}</h2><button class="quiet" type="button" aria-label={`Close ${picker.toLowerCase()} picker`} onclick={() => picker = null}>×</button></div>
		<div class="picker-options">
			{#if picker === 'Dates'}
				<button type="button" aria-pressed={!filters.from} onclick={() => choose(() => void history.setDates('', ''))}>All time</button>
				<button type="button" onclick={() => choose(() => void history.setMonth(0, currentMonth))}>This month · {month.format(currentMonth)}</button>
				<button type="button" onclick={() => choose(() => void history.setMonth(-1, currentMonth))}>Last month · {month.format(new Date(Date.UTC(currentMonth.getUTCFullYear(), currentMonth.getUTCMonth() - 1, 1)))}</button>
				<button type="button" aria-expanded={custom} onclick={() => custom = !custom}>Custom range <span aria-hidden="true">›</span></button>
				{#if custom}
					<form class="picker-form" onsubmit={(event) => { event.preventDefault(); choose(() => void history.setDates(from, to)); }}>
						<label class="field">From<input type="date" bind:value={from} max={to || undefined} required /></label>
						<label class="field">To<input type="date" bind:value={to} min={from || undefined} required /></label>
						<button class="primary" type="submit">Apply range</button>
					</form>
				{/if}
			{:else if picker === 'Category'}
				<button type="button" aria-pressed={filters.categoryId === null} onclick={() => choose(() => void history.setCategory(null))}>All categories</button>
				{#each ledger.categories as category (category.id)}
					<button type="button" aria-pressed={filters.categoryId === category.id} onclick={() => choose(() => void history.setCategory(category.id))}>{category.name}</button>
				{/each}
			{:else}
				<button type="button" aria-pressed={!filters.currency} onclick={() => choose(() => void history.setCurrency(''))}>All currencies</button>
				{#each knownCurrencies as code (code)}
					<button type="button" aria-pressed={filters.currency === code} onclick={() => choose(() => void history.setCurrency(code))}>{code}</button>
				{/each}
				<form class="picker-form" onsubmit={(event) => { event.preventDefault(); choose(() => void history.setCurrency(currency)); }}>
					<label class="field">Currency code<input bind:value={currency} pattern={'[A-Za-z]{3}'} maxlength="3" placeholder="USD" autocapitalize="characters" title="Enter a three-letter currency code" required /></label>
					<button class="primary" type="submit">Apply currency</button>
				</form>
			{/if}
		</div>
	{/if}
</dialog>

<dialog bind:this={deleteDialog} oncancel={cancelDelete} aria-labelledby="delete-title">
	{#if confirming}<h2 id="delete-title">Delete “{confirming.title}”?</h2><p>This permanently removes the expense. It cannot be undone.</p><div class="dialog-actions"><button class="quiet" onclick={() => confirming = null} disabled={deleting}>Cancel</button><button class="danger destructive" onclick={confirmDelete} disabled={deleting}>{deleting ? 'Deleting…' : 'Delete expense'}</button></div>{/if}
</dialog>

<style>
	.history h2 { color: var(--color-text); font: 400 clamp(1.75rem, 5vw, 2.5rem)/1.15 var(--font-display); }
	.ledger-search { display: flex; gap: .5rem; margin: 1rem 0 .625rem; }
	.ledger-search input { min-width: 0; }
	.ledger-filters { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; margin-bottom: 1rem; }
	.chip { display: inline-flex; max-width: 100%; border: 1px solid var(--color-border); border-radius: 2rem; background: var(--color-surface); color: var(--color-text); }
	.chip.applied { border-color: var(--color-accent); background: var(--color-surface-raised); color: var(--color-accent); }
	.chip button { min-width: 44px; min-height: 44px; border: 0; border-radius: inherit; padding: .375rem .75rem; background: none; color: inherit; cursor: pointer; font-weight: 600; text-align: start; }
	.chip .remove-chip { padding: 0; text-align: center; }
	.history h3 { margin: 1rem 0 0; padding-bottom: .25rem; border-bottom: 1px solid var(--color-divider); color: var(--color-muted); font-size: .8rem; letter-spacing: .05em; text-transform: uppercase; }
	.history .row-list { margin: 0; }
	.history .ledger-row { padding: 0; gap: .5rem; }
	.history .row-edit { min-width: 0; min-height: 56px; flex: 1; display: grid; grid-template-columns: auto minmax(2.5rem, 1fr) minmax(0, max-content) auto; align-items: center; gap: .5rem; border: 0; border-radius: .35rem; padding: .375rem .125rem; background: none; color: var(--color-text); cursor: pointer; text-align: start; }
	.history .row-edit:hover { background: var(--color-surface); }
	.history .row-edit span { margin: 0; }
	.history .row-edit .badge { display: grid; place-items: center; width: 2.125rem; height: 2.125rem; border-radius: .65rem; background: var(--color-surface-raised); color: var(--color-accent); font-size: .75rem; font-weight: 800; }
	.row-copy strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--color-text); font-size: .95rem; }
	.history .row-edit .metadata { font-size: .8rem; }
	.history .row-edit b { font: 700 .95rem var(--font-display); text-align: end; overflow-wrap: anywhere; white-space: normal; }
	.history .row-edit .chevron { color: var(--color-muted); font-size: 1.25rem; }
	.loading { color: var(--color-muted); padding-top: 1rem; }
	.picker { width: min(27rem, calc(100% - 2rem)); max-block-size: calc(100dvh - 2rem); }
	.picker-heading { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
	.picker-heading .quiet { text-align: center; }
	.picker-heading h2 { margin: 0; }
	.picker-options { display: grid; gap: .25rem; }
	.picker-options > button { min-height: 44px; text-align: start; border: 1px solid var(--color-border); border-radius: .5rem; padding: .4rem .65rem; background: var(--color-surface); color: var(--color-text); cursor: pointer; font-weight: 600; }
	.picker-options > button:hover, .picker-options > button[aria-pressed='true'] { background: var(--color-surface-raised); color: var(--color-accent); }
	.picker-form { display: grid; gap: .625rem; margin-top: .5rem; }
	@media (max-width: 899px) {
		.history { padding-bottom: 1rem; }
		.picker { margin: auto auto 0; width: 100%; max-width: 100%; border-radius: 1rem 1rem 0 0; padding-bottom: max(1.5rem, env(safe-area-inset-bottom)); }
	}
</style>
