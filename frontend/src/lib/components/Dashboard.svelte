<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import type { Dashboard, Expense } from '$lib/api/types';
	import { categoryShares } from '$lib/utils/category-shares';
	import { ledger } from '$lib/state/ledger.svelte';
	import { session } from '$lib/state/session.svelte';
	import CategoryBreakdown from './dashboard/CategoryBreakdown.svelte';
	import DashboardHeading from './dashboard/DashboardHeading.svelte';
	import MonthTotal from './dashboard/MonthTotal.svelte';
	import RecentExpenses from './dashboard/RecentExpenses.svelte';

	let { onAddExpense, onEditExpense, onViewHistory, onViewCategory, onLoaded }: {
		onAddExpense: (trigger: HTMLButtonElement) => void;
		onLoaded: (dashboard: Dashboard) => void;
		onEditExpense?: (expense: Expense, trigger: HTMLButtonElement) => void;
		onViewHistory: () => void;
		onViewCategory: (categoryId: number, month: string, currency: string, trigger: HTMLButtonElement) => void;
	} = $props();

	let dashboard = $state.raw<Dashboard | null>(null);
	let selectedCurrency = $state('');
	let loading = $state(false);
	let error = $state('');
	let categoryNames = $derived(new Map(ledger.categories.map((category) => [category.id, category.name])));
	let currency = $derived(dashboard?.currencies.find((item) => item.currency === selectedCurrency) ?? null);
	let selectedCategoryShares = $derived.by(() => currency ? categoryRows(currency.categories) : []);

	onMount(() => void load());
	let request = 0;
	onDestroy(() => { request++; });

	export async function load() {
		const id = ++request;
		const current = () => request === id;
		loading = true;
		error = '';
		try {
			const response = await ledger.dashboard();
			if (!current()) return;
			dashboard = response;
			onLoaded(response);
			if (!response.currencies.some((item) => item.currency === selectedCurrency)) {
				selectedCurrency = response.currencies.find((item) => item.currency === session.current?.defaultCurrency)?.currency ?? response.currencies[0]?.currency ?? '';
			}
		} catch {
			if (!current()) return;
			error = dashboard
				? 'Could not refresh Overview. Totals may be out of date.'
				: 'Could not load your dashboard. Please try again.';
		} finally {
			if (current()) loading = false;
		}
		return current;
	}

	function categoryRows(categories: { categoryId: number; amountMinor: string }[]) {
		const shares = categoryShares(categories.map((item) => item.amountMinor));
		return categories.map((category, index) => ({ category, share: shares[index] }));
	}

	const monthYearFormat = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric', timeZone: 'UTC' });
	const monthFormat = new Intl.DateTimeFormat(undefined, { month: 'long', timeZone: 'UTC' });
</script>

 <section class="dashboard" aria-labelledby={dashboard ? 'dashboard-title' : undefined}>
	{#if loading && !dashboard}
		<p class="status">Loading your dashboard...</p>
	{:else if error}
		<div class="dashboard-message"><p class="error" role="alert">{error}</p><button class="primary" onclick={() => void load()}>Retry</button></div>
	{/if}
	{#if dashboard}
		{@const month = dashboard.month}
		{@const monthDate = new Date(`${month}-01T00:00:00Z`)}
		{@const monthLabel = monthYearFormat.format(monthDate)}
		<div class="dashboard-overview" class:has-breakdown={!!currency}>
			<DashboardHeading currencies={dashboard.currencies} {monthLabel} bind:selectedCurrency />
			{#if currency}
				<MonthTotal {currency} />
				<CategoryBreakdown {currency} {month} {monthLabel} names={categoryNames} shares={selectedCategoryShares} {onViewCategory} />
			{:else}
				<section class="dashboard-empty" aria-labelledby="empty-dashboard-title">
					{#if dashboard.recentExpenses.length === 0}
						<p class="dashboard-eyebrow">Ready when you are</p>
						<h2 id="empty-dashboard-title">Add your first expense to see where it goes.</h2>
						<button class="primary" onclick={(event) => onAddExpense(event.currentTarget)}><span aria-hidden="true">+</span> Add expense</button>
					{:else}
						<h2 id="empty-dashboard-title">No spending in {monthFormat.format(monthDate)} yet.</h2>
					{/if}
				</section>
			{/if}

			<RecentExpenses expenses={dashboard.recentExpenses} names={categoryNames} stale={loading || !!error} {onViewHistory} {onEditExpense} />
		</div>
	{/if}
</section>

<style>
	.dashboard {
		padding: 1.25rem 0;
	}

	.dashboard-overview {
		display: grid;
		gap: 1rem;
		grid-template-columns: minmax(0, 1fr);
	}

	.dashboard-eyebrow {
		color: var(--color-muted);
		font-size: .69rem;
		font-weight: 700;
		letter-spacing: .14em;
		margin: 0;
		text-transform: uppercase;
	}

	.dashboard-empty,
	.dashboard-message {
		background: var(--color-surface);
		border: 1px solid var(--color-border);
		border-radius: 1.125rem;
		display: grid;
		gap: .75rem;
		padding: 1.375rem;
	}

	.dashboard-empty h2 {
		font: 400 1.625rem/1.15 Georgia, serif;
		margin: 0;
	}

	.dashboard-empty .primary {
		border-radius: .875rem;
		min-height: 3.25rem;
	}

	.dashboard-message .primary {
		justify-self: start;
	}

	@media (min-width: 900px) {
		.dashboard-overview {
			align-items: start;
			column-gap: 1.75rem;
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}

		.dashboard-overview :global(.dashboard-heading) {
			grid-column: 1 / -1;
		}

 		.dashboard-overview.has-breakdown {
 			grid-template-rows: auto max-content auto;
 		}

		.dashboard-overview.has-breakdown :global(.month-total) {
			grid-area: 2 / 1;
		}

		.dashboard-overview :global(.breakdown) {
			grid-area: 2 / 2 / span 2;
		}

		.dashboard-overview.has-breakdown :global(.recent-expenses) {
			grid-area: 3 / 1;
		}
	}
</style>
