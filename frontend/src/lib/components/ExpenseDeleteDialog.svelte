<script lang="ts">
	import { onMount, tick } from 'svelte';
	import type { Expense } from '$lib/api/types';
	import { MutationUnconfirmedError } from '$lib/api/client';
	import { ledger } from '$lib/state/ledger.svelte';
	import { formatCurrency } from '$lib/utils/format-currency';
	import { keepTabInDialog } from '$lib/utils/modal-focus';

	let { expense, onCancel, onDone }: {
		expense: Expense;
		onCancel: (unconfirmed: boolean) => void;
		onDone: (result: 'deleted' | 'absent') => void;
	} = $props();
	const id = $props.id();
	const dateFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' });
	let dialog: HTMLDialogElement;
	let cancelButton: HTMLButtonElement;
	let deleting = $state(false);
	let failure = $state<'failed' | 'unknown' | null>(null);
	let category = $derived(ledger.categories.find(({ id }) => id === expense.categoryId)?.name);

	onMount(() => {
		const active = document.activeElement;
		if (active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement) active.blur();
		dialog.showModal();
		cancelButton.focus();
	});

	function cancel(event?: Event) {
		event?.preventDefault();
		if (deleting) return;
		dialog.close();
		onCancel(failure === 'unknown');
	}

	async function confirm() {
		if (deleting) return;
		deleting = true;
		try {
			const result = await ledger.remove(expense.id);
			if (dialog.open) {
				dialog.close();
				onDone(result);
			}
		} catch (cause) {
			if (failure !== 'unknown') failure = cause instanceof MutationUnconfirmedError ? 'unknown' : 'failed';
		} finally {
			deleting = false;
		}
		await tick();
		if (dialog?.open) cancelButton.focus();
	}
</script>

<dialog bind:this={dialog} role="alertdialog" aria-labelledby={`${id}-title`} aria-describedby={`${id}-description`} oncancel={cancel} onkeydown={keepTabInDialog}>
	<h2 id={`${id}-title`}>Delete “{expense.title}”?</h2>
	<p id={`${id}-description`}>
		{[formatCurrency(expense), category, dateFormat.format(new Date(expense.date))].filter(Boolean).join(' · ')}.
		This permanently removes the expense and cannot be undone.
	</p>
	<p class="message" role="alert">
		{#if !deleting && failure === 'unknown'}Couldn't confirm deletion. You can retry this expense.
		{:else if !deleting && failure === 'failed'}Could not delete the expense. Please try again.
		{/if}
	</p>
	<div class="dialog-actions">
		<button type="button" class="quiet" bind:this={cancelButton} onclick={cancel} disabled={deleting}>Cancel</button>
		<button type="button" class="danger destructive" onclick={confirm} disabled={deleting}>
			{deleting ? 'Deleting…' : failure ? 'Delete again' : 'Delete expense'}
		</button>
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
