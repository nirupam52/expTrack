<script lang="ts">
	import type { Dashboard } from '$lib/api/types';
	import { formatCurrency } from '$lib/utils/format-currency';

	type CategoryRow = { category: { categoryId: number; amountMinor: string }; share: number };

	// Indexed by the fixed API category IDs, so colors survive sorting and currency changes.
	const swatches: Record<number, string> = {
		1: '#7d8fb8', 2: '#62b9bd', 3: '#c0674f', 4: '#9a8054',
		5: '#d5839b', 6: '#7fae95', 7: '#b48ab0', 8: '#34785f',
		9: '#725ab0', 10: '#a59d8c', 11: '#e7a47b', 12: '#be6eb5',
		13: '#6caa5c', 14: '#d6b45a', 15: '#4d9bdf', 16: '#c36075',
	};

	let { month, monthLabel, currency, names, shares, onViewCategory }: {
		month: string;
		monthLabel: string;
		currency: Dashboard['currencies'][number];
		names: Map<number, string>;
		shares: CategoryRow[];
		onViewCategory: (categoryId: number, month: string, currency: string, trigger: HTMLButtonElement) => void;
	} = $props();
</script>

<section class="breakdown" aria-labelledby="breakdown-title">
	<h2 id="breakdown-title">Where it went · {currency.currency}</h2>
	<div class="spending-ribbon" aria-hidden="true">
		{#each shares as { category } (category.categoryId)}
			<span style:--amount={category.amountMinor} style:--category-color={swatches[category.categoryId]}></span>
		{/each}
	</div>
	<ul class="category-list">
		{#each shares as { category, share } (category.categoryId)}
			{@const name = names.get(category.categoryId) ?? 'Unknown category'}
			<li style:--category-color={swatches[category.categoryId]}>
				<button aria-label={`View ${name} expenses for ${monthLabel} in ${currency.currency}`} onclick={(event) => onViewCategory(category.categoryId, month, currency.currency, event.currentTarget)}>
					<span class="category-name">{name}</span>
					<strong>{formatCurrency({ amountMinor: category.amountMinor, currency: currency.currency, fractionDigits: currency.fractionDigits })}</strong>
					<span class="share">{share}%</span>
					<span class="chevron" aria-hidden="true">›</span>
				</button>
			</li>
		{/each}
	</ul>
</section>

<style>
	#breakdown-title {
		font-size: .9375rem;
		font-weight: 700;
		letter-spacing: normal;
		margin: 0 0 .625rem;
	}

	.spending-ribbon {
		border-radius: 999px;
		display: flex;
		gap: 2px;
		height: .5rem;
		overflow: hidden;
	}

	.spending-ribbon span {
		background: var(--category-color, var(--color-accent));
		flex: var(--amount) 1 0;
	}

	.category-list {
		list-style: none;
		margin: .25rem 0 0;
		padding: 0;
	}

	.category-list li {
		border-bottom: 1px solid var(--color-border);
		padding: 0;
	}

	.category-list button {
		align-items: center;
		background: transparent;
		border: 0;
		color: var(--color-text);
		cursor: pointer;
		display: grid;
		font-size: .875rem;
		gap: clamp(.25rem, 2vw, .625rem);
		grid-template-columns: .625rem minmax(0, 1fr) fit-content(50%) 2rem .5rem;
		min-height: 2.75rem;
		padding: .375rem 0;
		text-align: left;
		width: 100%;
	}

	.category-list button::before {
		background: var(--category-color, var(--color-accent));
		border-radius: 3px;
		content: '';
		height: .625rem;
	}

	.category-list .category-name {
		color: inherit;
	}

	.category-name,
	.category-list strong {
		overflow-wrap: anywhere;
	}

	.category-list button:hover .category-name,
	.category-list button:focus-visible .category-name {
		text-decoration: underline;
	}

	.category-list strong {
		font-variant-numeric: tabular-nums;
		font-weight: 600;
		text-align: end;
	}

	.share,
	.chevron {
		color: var(--color-muted);
		text-align: end;
	}

	.share {
		font-size: .75rem;
	}
</style>
