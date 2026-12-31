<script lang="ts">
	import type { Expense } from '$lib/api/types';
	import { formatCurrency } from '$lib/utils/format-currency';

	let { expenses, names, stale, onViewHistory, onEditExpense }: {
		expenses: Expense[];
		names: Map<number, string>;
		stale: boolean;
		onViewHistory: () => void;
		onEditExpense?: (expense: Expense, trigger: HTMLButtonElement) => void;
	} = $props();

	const dateFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' });
</script>

{#snippet row(expense: Expense, category: string)}
	<span class="monogram" aria-hidden="true">{category.slice(0, 2).toUpperCase()}</span>
	<span class="expense-copy">
		<strong>{expense.title}</strong>
		<span class="expense-meta">{category} · <time datetime={expense.date}>{dateFormat.format(new Date(`${expense.date}T00:00:00Z`))}</time></span>
	</span>
	<span class="expense-amount">{formatCurrency(expense)}</span>
	{#if onEditExpense}<span class="chevron" aria-hidden="true">›</span>{/if}
{/snippet}

<section class="recent-expenses" aria-labelledby="recent-title">
	<div class="section-heading">
		<h2 id="recent-title">Latest <span>· all currencies &amp; dates</span></h2>
		{#if expenses.length}
			<button class="history-link" onclick={onViewHistory}>History <span aria-hidden="true">›</span></button>
		{/if}
	</div>
	{#if expenses.length}
		<ul inert={stale}>
			{#each expenses as expense (expense.id)}
				{@const category = names.get(expense.categoryId) ?? 'Unknown category'}
				<li>
					{#if onEditExpense}
						<button class="expense-row editable" data-expense-id={expense.id} aria-label={`Edit ${expense.title}`} onclick={(event) => onEditExpense?.(expense, event.currentTarget)}>
							{@render row(expense, category)}
						</button>
					{:else}
						<div class="expense-row">{@render row(expense, category)}</div>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="dashboard-empty-copy">No expenses yet.</p>
	{/if}
</section>

<style>
	.section-heading {
		align-items: center;
		display: flex;
		gap: .25rem .75rem;
		justify-content: space-between;
		min-height: 2.75rem;
	}

	#recent-title {
		font-size: .9375rem;
		font-weight: 700;
		letter-spacing: normal;
		margin: 0;
	}

	.history-link {
		background: none;
		border: 0;
		color: var(--color-accent);
		cursor: pointer;
 		font-size: .8125rem;
 		font-weight: 600;
 		min-height: 2.75rem;
 		min-width: 2.75rem;
 		padding: 0;
		white-space: nowrap;
	}

	.history-link:hover {
		text-decoration: underline;
	}

	.recent-expenses ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}

	.recent-expenses li {
		border-bottom: 1px solid var(--color-border);
		padding: 0;
	}

	.expense-row {
		align-items: center;
		background: transparent;
		border: 0;
		color: var(--color-text);
		display: grid;
		gap: clamp(.375rem, 2vw, .75rem);
		grid-template-columns: 2.25rem minmax(0, 1fr) fit-content(45%);
		min-height: 3.625rem;
		padding: .375rem 0;
		text-align: left;
		width: 100%;
	}

	.editable {
		cursor: pointer;
		grid-template-columns: 2.25rem minmax(0, 1fr) fit-content(45%) .5rem;
	}

	.editable:hover strong,
	.editable:focus-visible strong {
		text-decoration: underline;
	}

	.monogram {
		background: var(--color-surface-raised);
		border-radius: .6875rem;
		color: var(--color-accent);
		display: grid;
		font-size: .75rem;
		font-weight: 700;
		height: 2.25rem;
		place-items: center;
	}

	.expense-copy {
		display: grid;
		overflow-wrap: anywhere;
	}

	.expense-copy strong,
	.expense-row .expense-amount {
		color: var(--color-text);
		font-size: .9rem;
		font-weight: 600;
	}

	.expense-meta,
	.chevron,
	.dashboard-empty-copy {
		color: var(--color-muted);
	}

	.expense-meta {
		font-size: .78rem;
	}

	.expense-amount {
		font-variant-numeric: tabular-nums;
		overflow-wrap: anywhere;
		text-align: end;
	}

	.dashboard-empty-copy {
		font-size: .875rem;
		margin: 0;
	}
</style>
