<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import type { Category, ExpenseDraft } from '$lib/api/types';
	import { today } from '$lib/utils/date';

	let {
		draft = $bindable(), categories, quickCategoryIds, fractionDigits = 2, editing, busy,
		amountError, onSave, onDirty, status, recovery, formId
	}: {
		draft: ExpenseDraft;
		categories: readonly Category[];
		quickCategoryIds?: readonly number[];
		fractionDigits?: number;
		editing: boolean;
		busy: boolean;
		amountError: string;
		onSave: (another: boolean) => Promise<boolean>;
		onDirty: () => void;
		status?: string;
		recovery?: Snippet;
		formId: string;
	} = $props();

	const id = $props.id();
	let amountInput: HTMLInputElement;
	let titleInput: HTMLInputElement;
	let noteInput: HTMLInputElement;
	let dateTrigger: HTMLButtonElement;
	let categoryTrigger: HTMLButtonElement;
	let dateInput: HTMLInputElement | undefined = $state();
	let showAll = $state(false);
	let showDate = $state(false);
	let checked = $state(false);
	let serverField = $derived(/^(Title|Category|Date|Note)\b/.exec(amountError)?.[1] ?? 'Amount');
	let amountMessage = $derived(checked && !draft.amount.trim() ? 'Enter an amount.' : serverField === 'Amount' ? amountError : '');
	let titleMessage = $derived(checked && !draft.title.trim() ? 'Enter a title.' : serverField === 'Title' ? amountError : '');
	let categoryMessage = $derived(checked && draft.categoryId === null ? 'Choose a category' : serverField === 'Category' ? amountError : '');
	let dateMessage = $derived(checked && !draft.date ? 'Choose a date.' : serverField === 'Date' ? amountError : '');
	let noteMessage = $derived(serverField === 'Note' ? amountError : '');
	let saving = false;

	const current = today();
	const prior = previousDay(current);
	const dateFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' });
	const datedYearFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' });
	let customDate = $derived(draft.date && draft.date !== current && draft.date !== prior
		? (draft.date.slice(0, 4) === current.slice(0, 4) ? dateFormat : datedYearFormat).format(new Date(draft.date))
		: '');
	const placeholder = $derived(fractionDigits ? `0.${'0'.repeat(fractionDigits)}` : '0');
	const quickCategories = $derived.by(() => {
		const quick: Category[] = [];
		for (const categoryId of quickCategoryIds ?? []) {
			const category = categories.find((item) => item.id === categoryId);
			if (category && !quick.includes(category)) quick.push(category);
			if (quick.length === 4) break;
		}
		return quick.length ? quick : categories.slice(0, 4);
	});
	const otherSelected = $derived(
		quickCategories.some((category) => category.id === draft.categoryId)
			? undefined
			: categories.find((category) => category.id === draft.categoryId)
	);

	$effect(() => {
		if (!amountError || busy) return;
		const field = serverField === 'Title' ? titleInput : serverField === 'Category' ? categoryTrigger :
			serverField === 'Date' ? dateInput ?? dateTrigger : serverField === 'Note' ? noteInput : amountInput;
		field?.focus();
	});

	function selectCategory(categoryId: number) {
		draft.categoryId = categoryId;
		if (showAll) {
			showAll = false;
			categoryTrigger.focus();
		}
		onDirty();
	}

	function previousDay(current: string) {
		const date = new Date(`${current}T12:00:00Z`);
		date.setUTCDate(date.getUTCDate() - 1);
		return date.toISOString().slice(0, 10);
	}

	function chooseDate(date: string) {
		draft.date = date;
		showDate = false;
		onDirty();
	}

	async function toggleDate() {
		showDate = !showDate;
		if (showDate) {
			await tick();
			dateInput?.focus();
		}
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy || saving) return;
		checked = true;
		const invalid = !draft.amount.trim() ? amountInput : !draft.title.trim() ? titleInput :
			draft.categoryId === null ? categoryTrigger : !draft.date ? dateInput ?? dateTrigger : undefined;
		if (invalid) {
			await tick();
			invalid.focus();
			return;
		}
		checked = false;
		const another = !editing && (event.submitter as HTMLButtonElement | null)?.value === 'another';
		saving = true;
		try {
			if ((await onSave(another)) && another) {
				draft.amount = '';
				draft.title = '';
				draft.note = '';
				await tick();
				amountInput.focus();
			}
		} finally {
			saving = false;
		}
	}
</script>

{#snippet categoryChip(category: Category)}
	<button type="button" class="chip" aria-pressed={draft.categoryId === category.id}
		disabled={busy} onclick={() => selectCategory(category.id)}>
		{#if draft.categoryId === category.id}<span aria-hidden="true">✓&nbsp;</span>{/if}{category.name}
	</button>
{/snippet}

<form id={formId} class="form-stack" novalidate oninput={onDirty} onsubmit={submit} aria-busy={busy}>
	{#if recovery}{@render recovery()}{/if}
	{#if status}<p class="status-note" role="status">{status}</p>{/if}

	<div class="field">
		<label for={`${id}-amount`}>Amount</label>
		<div class="amount-row">
			<input id={`${id}-amount`} class="amount" type="text" inputmode="decimal" autocomplete="off"
				data-sheet-initial-focus bind:this={amountInput} bind:value={draft.amount} {placeholder}
				aria-invalid={!!amountMessage} aria-describedby={amountMessage ? `${id}-amount-error` : undefined}
				disabled={busy} required />
			<span class="currency">{draft.currency} · {editing ? 'recorded' : 'captured'}</span>
		</div>
		{#if amountMessage}<p class="entry-error" id={`${id}-amount-error`} role="alert">{amountMessage}</p>{/if}
	</div>

	<label class="field">
		What was it?
		<input bind:this={titleInput} bind:value={draft.title} maxlength="120" placeholder="Coffee" autocomplete="off" disabled={busy} required
			aria-invalid={!!titleMessage} aria-describedby={titleMessage ? `${id}-title-error` : undefined} />
	</label>
	{#if titleMessage}<p class="entry-error" id={`${id}-title-error`} role="alert">{titleMessage}</p>{/if}

	<fieldset class="entry-group" aria-describedby={categoryMessage ? `${id}-category-error` : undefined}>
		<legend>Category <span>· required</span></legend>
		<div class="chips">
			{#if !showAll}
				{#each quickCategories as category (category.id)}{@render categoryChip(category)}{/each}
				{#if otherSelected}{@render categoryChip(otherSelected)}{/if}
			{/if}
			<button type="button" class="chip more" bind:this={categoryTrigger} aria-expanded={showAll}
				aria-controls={`${id}-all-categories`} disabled={busy} onclick={() => (showAll = !showAll)}>
				All {categories.length} <span aria-hidden="true">{showAll ? '▾' : '›'}</span>
			</button>
		</div>
		<div class="chips" id={`${id}-all-categories`} hidden={!showAll}>
			{#if showAll}
				{#each categories as category (category.id)}{@render categoryChip(category)}{/each}
			{/if}
		</div>
		{#if categoryMessage}<p class="entry-error" id={`${id}-category-error`} role="alert">{categoryMessage}</p>{/if}
	</fieldset>

	<fieldset class="entry-group" aria-describedby={dateMessage ? `${id}-date-error` : undefined}>
		<legend>Date</legend>
		<div class="chips">
			<button type="button" class="chip" aria-pressed={draft.date === current} disabled={busy} onclick={() => chooseDate(current)}>Today</button>
			<button type="button" class="chip" aria-pressed={draft.date === prior} disabled={busy} onclick={() => chooseDate(prior)}>Yesterday</button>
			<button type="button" class="chip more" bind:this={dateTrigger} aria-expanded={showDate || !draft.date} aria-controls={`${id}-custom-date`}
				aria-label={customDate ? `Pick date: ${customDate}` : undefined} disabled={busy} onclick={toggleDate}>
				{customDate || 'Pick date'} <span aria-hidden="true">▾</span>
			</button>
		</div>
		<div id={`${id}-custom-date`} hidden={!showDate && !!draft.date}>
			{#if showDate || !draft.date}
				<label class="field custom-date">
					Custom date
					<input type="date" bind:this={dateInput} bind:value={draft.date} disabled={busy} required />
				</label>
			{/if}
		</div>
		{#if dateMessage}<p class="entry-error" id={`${id}-date-error`} role="alert">{dateMessage}</p>{/if}
	</fieldset>

	<label class="field">
		<span><strong>Note</strong> (optional)</span>
		<input bind:this={noteInput} bind:value={draft.note} maxlength="500" placeholder="Anything useful" disabled={busy}
			aria-invalid={!!noteMessage} aria-describedby={noteMessage ? `${id}-note-error` : undefined} />
	</label>
	{#if noteMessage}<p class="entry-error" id={`${id}-note-error`} role="alert">{noteMessage}</p>{/if}

</form>

<style>
	.amount-row { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; }
	.amount-row .amount { flex: 1; width: 0; min-width: 7rem; font: 2.25rem / 1.05 var(--font-display); }
	.currency { background: var(--color-surface-raised); border-radius: 1rem; padding: .4rem .6rem; white-space: nowrap; }
	.entry-group { min-width: 0; margin: 0; border: 0; padding: 0; }
	.entry-group legend { color: var(--color-label); font-size: .88rem; font-weight: 700; margin-bottom: .4rem; padding: 0; }
	.entry-group legend span { font-weight: 400; }
	.chips { display: flex; flex-wrap: wrap; gap: .45rem; }
	.chips + .chips:not([hidden]), .custom-date { margin-top: .45rem; }
	.chips[hidden] { display: none; }
	.chip { min-width: 44px; min-height: 44px; border: 1px solid var(--color-border); border-radius: 1.5rem; padding: .4rem .75rem; background: var(--color-surface); color: var(--color-text); cursor: pointer; }
	.chip[aria-pressed='true'] { color: var(--color-accent); background: var(--color-surface-raised); border-color: var(--color-accent); font-weight: 700; }
	.more { color: var(--color-link); }
	.chip:disabled { cursor: wait; opacity: .65; }
	.entry-error { margin: .35rem 0 0; color: var(--color-danger); font-size: .9rem; }
</style>
