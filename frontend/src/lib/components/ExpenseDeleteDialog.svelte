<script lang="ts">
	import { onMount, tick } from 'svelte';
	import type { Expense } from '$lib/api/types';
	import { reconcileExpenseDeletion } from '$lib/state/expense-delete';
	import { ledger } from '$lib/state/ledger.svelte';
	import { formatCurrency } from '$lib/utils/format-currency';
	import { keepTabInDialog } from '$lib/utils/modal-focus';

	let { expense, onCancel, onDeleted }: {
		expense: Expense;
		onCancel: (unconfirmed: boolean) => void;
		onDeleted: (expense: Expense) => void;
	} = $props();
	const id = $props.id();
	const dateFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' });
	let dialog: HTMLDialogElement;
	let cancelButton: HTMLButtonElement;
	let state = $state<'ready' | 'deleting' | 'checking' | 'present' | 'unknown'>('ready');
	let locked = $derived(state === 'deleting' || state === 'checking');
	let category = $derived(ledger.categories.find(({ id }) => id === expense.categoryId)?.name);

	onMount(() => {
		const active = document.activeElement;
		if (active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement) active.blur();
		dialog.showModal();
		cancelButton.focus();
	});

	function cancel(event?: Event) {
		event?.preventDefault();
		if (locked) return;
		dialog.close();
		onCancel(state === 'unknown');
	}

	async function confirm() {
		if (locked || state === 'unknown') return;
		const target = expense;
		state = 'deleting';
		try {
			await ledger.remove(target.id);
		} catch {
			state = 'checking';
			state = await reconcileExpenseDeletion(target);
			await tick();
			if (dialog?.open) cancelButton.focus();
			return;
		}
		if (dialog?.open) {
			dialog.close();
			onDeleted(target);
		}
	}
</script>

<dialog bind:this={dialog} role="alertdialog" aria-labelledby={`${id}-title`} aria-describedby={`${id}-description`} oncancel={cancel} onkeydown={keepTabInDialog}>
	<h2 id={`${id}-title`}>Delete “{expense.title}”?</h2>
	<p id={`${id}-description`}>
		{[formatCurrency(expense), category, dateFormat.format(new Date(expense.date))].filter(Boolean).join(' · ')}.
		This permanently removes the expense and cannot be undone.
	</p>
	<p class="message" role="alert">
		{#if state === 'checking'}Couldn't confirm deletion. Checking your ledger…
		{:else if state === 'present'}Couldn't confirm deletion. It's still in your ledger.
		{:else if state === 'unknown'}Couldn't confirm whether it was deleted. Check History before trying again.
		{/if}
	</p>
	<div class="dialog-actions">
		<button type="button" class="quiet" bind:this={cancelButton} onclick={cancel} disabled={locked}>{state === 'unknown' ? 'Close' : 'Cancel'}</button>
		{#if state !== 'unknown'}
			<button type="button" class="danger destructive" onclick={confirm} disabled={locked}>
				{state === 'deleting' ? 'Deleting…' : state === 'present' ? 'Delete again' : 'Delete expense'}
			</button>
		{/if}
	</div>
</dialog>

<style>
	dialog {
		background: var(--color-surface);
		border: 1px solid var(--color-border);
		border-radius: 1rem;
		color: var(--color-text);
		max-width: min(calc(100% - 2rem), 27rem);
		overflow-wrap: anywhere;
		padding: 1.5rem;
	}
	dialog::backdrop { background: rgb(0 0 0 / .65); }
	h2, p { margin: 0 0 .75rem; }
	p { color: var(--color-muted); line-height: 1.5; }
	dialog .message { color: var(--color-danger); }
	.message:empty { margin: 0; }
	.dialog-actions { display: flex; flex-wrap: wrap; gap: .75rem; justify-content: flex-end; }
	button { min-height: 44px; }
</style>
