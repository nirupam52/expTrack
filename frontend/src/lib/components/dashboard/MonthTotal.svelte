<script lang="ts">
	import type { Dashboard } from '$lib/api/types';
	import { formatCurrency } from '$lib/utils/format-currency';

	let { currency }: { currency: Dashboard['currencies'][number] } = $props();
	let categoryCount = $derived(currency.categories.length);
</script>

<section class="month-total" aria-label={`Total spending in ${currency.currency}`}>
	<p class="label">Spent in {currency.currency}</p>
	<strong>{formatCurrency({ amountMinor: currency.totalMinor, currency: currency.currency, fractionDigits: currency.fractionDigits })}</strong>
	<p class="detail">{categoryCount} {categoryCount === 1 ? 'category' : 'categories'} · other currencies are totalled separately</p>
</section>

<style>
	.month-total {
		background: #1d3a2e;
		background: light-dark(#1f5a45, #1d3a2e);
		border-radius: 1.375rem;
		color: #f4f1e8;
		display: grid;
		overflow: hidden;
		padding: 1.125rem 1.25rem;
		position: relative;
	}

	.month-total::after {
		border: 1px solid rgb(255 255 255 / .12);
		border-radius: 50%;
		box-shadow: 0 0 0 22px rgb(255 255 255 / .03), 0 0 0 44px rgb(255 255 255 / .03);
		content: '';
		height: 13.75rem;
		pointer-events: none;
		position: absolute;
		right: -3.75rem;
		top: -2.5rem;
		width: 13.75rem;
	}

	.label {
		font-size: .69rem;
		font-weight: 700;
		letter-spacing: .14em;
		margin: 0;
		text-transform: uppercase;
	}

	.month-total strong {
		font: 400 clamp(2rem, 11vw, 2.75rem)/1.05 Georgia, serif;
		letter-spacing: -.02em;
		margin: .5rem 0 .375rem;
		overflow-wrap: anywhere;
	}

	.detail {
		font-size: .8125rem;
		margin: 0;
	}
</style>
