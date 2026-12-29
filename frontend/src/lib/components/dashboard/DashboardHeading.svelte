<script lang="ts">
	import type { Dashboard } from '$lib/api/types';

	let { monthLabel, currencies, selectedCurrency = $bindable('') }: {
		monthLabel: string;
		currencies: Dashboard['currencies'];
		selectedCurrency?: string;
	} = $props();
	let currencyPosition = $derived(currencies.findIndex((item) => item.currency === selectedCurrency) + 1);
</script>

<div class="dashboard-heading">
	<div>
		<p>{monthLabel} · whole month (UTC)</p>
		<h1 id="dashboard-title" tabindex="-1">Overview</h1>
	</div>
	{#if currencies.length > 1}
		<label class="currency-picker">
			<span aria-hidden="true">{selectedCurrency} ▾ <small>{currencyPosition} of {currencies.length}</small></span>
			<select aria-label="Dashboard currency" bind:value={selectedCurrency}>
				{#each currencies as item (item.currency)}<option value={item.currency}>{item.currency}</option>{/each}
			</select>
		</label>
	{/if}
</div>

<style>
	.dashboard-heading {
		align-items: end;
		display: grid;
		gap: 0 1rem;
		grid-template-columns: minmax(0, 1fr) auto;
	}

	.dashboard-heading h1 {
		font: 400 clamp(2.125rem, 5vw, 2.5rem)/1 Georgia, serif;
		letter-spacing: -.02em;
		margin: 0;
	}

	.dashboard-heading p {
		color: var(--color-muted);
		font-size: .69rem;
		font-weight: 700;
		letter-spacing: .14em;
		margin: 0 0 .375rem;
		text-transform: uppercase;
	}

	.currency-picker {
		align-items: center;
		background: var(--color-surface);
		border: 1px solid var(--color-border);
		border-radius: 999px;
		display: inline-flex;
		font-size: .84rem;
		font-weight: 600;
		min-height: 2.75rem;
		padding: 0 .875rem;
		position: relative;
		white-space: nowrap;
	}

	.currency-picker small {
		color: var(--color-muted);
		font-size: inherit;
		font-weight: 500;
		margin-inline-start: .2rem;
	}

 	.currency-picker select {
 		cursor: pointer;
 		height: 100%;
 		inset: 0;
 		min-height: 2.75rem;
		opacity: 0;
		position: absolute;
		width: 100%;
	}

	.currency-picker:focus-within {
		outline: 3px solid var(--color-focus);
		outline-offset: 2px;
	}
</style>
