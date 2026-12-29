<script lang="ts">
	import { onMount, type Snippet } from 'svelte';

	let { title, busy = false, onRequestClose, children, footer }: {
		title: string;
		busy?: boolean;
		onRequestClose: () => void;
		children: Snippet;
		footer?: Snippet;
	} = $props();

	const id = $props.id();
	const titleId = `${id}-title`;
	let dialog: HTMLDialogElement;
	let body: HTMLDivElement;
	let returnFocus: HTMLElement | null = null;
	let revealFrame = 0;

	export function open(trigger?: HTMLElement) {
		if (dialog.open) return;
		returnFocus = trigger ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
		dialog.showModal();
		body.scrollTop = 0;
		updateViewport();
		focusInitial();
	}

	export function close() {
		if (!dialog.open) return;
		dialog.close();
		const trigger = returnFocus;
		returnFocus = null;
		if (trigger?.isConnected) trigger.focus({ preventScroll: true });
	}

	export function focusInitial() {
		const target = body.querySelector<HTMLElement>('[data-sheet-initial-focus]') ??
			body.querySelector<HTMLInputElement>('input[inputmode="decimal"]');
		target?.focus({ preventScroll: true });
		scheduleReveal();
	}

	function requestClose() {
		if (!busy) onRequestClose();
	}

	function cancel(event: Event) {
		event.preventDefault();
		requestClose();
	}

	function blockWhileBusy(event: Event) {
		if (!busy) return;
		event.preventDefault();
		event.stopPropagation();
	}

	function scheduleReveal() {
		if (revealFrame || !dialog.open) return;
		revealFrame = requestAnimationFrame(() => {
			revealFrame = 0;
			const field = document.activeElement;
			if (!dialog.open || !(field instanceof HTMLElement) || field === body || !body.contains(field) || field.closest('.form-actions')) return;
			const viewport = body.getBoundingClientRect();
			const bounds = field.getBoundingClientRect();
			const actions = footer ? null : body.querySelector('.form-actions');
			const visibleTop = viewport.top + 8;
			const visibleBottom = Math.min(viewport.bottom, actions?.getBoundingClientRect().top ?? viewport.bottom) - 8;
			if (bounds.top < visibleTop) body.scrollTop += bounds.top - visibleTop;
			else if (bounds.bottom > visibleBottom) body.scrollTop += bounds.bottom - visibleBottom;
		});
	}

	function updateViewport() {
		if (!dialog.open) return;
		const viewport = window.visualViewport;
		if (viewport) {
			const bottom = viewport.offsetTop + viewport.height;
			dialog.style.setProperty('--sheet-viewport-height', `${viewport.height}px`);
			dialog.style.setProperty('--sheet-viewport-bottom', `${bottom}px`);
			dialog.style.setProperty('--sheet-bottom-safe-area', bottom < document.documentElement.clientHeight - 1 ? '0px' : 'env(safe-area-inset-bottom)');
		}
		scheduleReveal();
	}

	onMount(() => {
		const viewport = window.visualViewport;
		viewport?.addEventListener('resize', updateViewport);
		viewport?.addEventListener('scroll', updateViewport);
		window.addEventListener('resize', updateViewport);
		return () => {
			viewport?.removeEventListener('resize', updateViewport);
			viewport?.removeEventListener('scroll', updateViewport);
			window.removeEventListener('resize', updateViewport);
			cancelAnimationFrame(revealFrame);
		};
	});
</script>

<dialog bind:this={dialog} class="expense-sheet" aria-labelledby={titleId} oncancel={cancel}
	onclickcapture={blockWhileBusy} onsubmitcapture={blockWhileBusy} onfocusin={scheduleReveal}>
	<div class="sheet-heading">
		<h2 id={titleId}>{title}</h2>
		<button class="sheet-close" type="button" aria-label="Close expense sheet" disabled={busy} onclick={requestClose}>×</button>
	</div>
	<fieldset class="sheet-content" disabled={busy}>
		<div bind:this={body} class="sheet-body" class:legacy-footer={!footer}>
			{@render children()}
		</div>
		{#if footer}<div class="sheet-footer">{@render footer()}</div>{/if}
	</fieldset>
</dialog>

<style>
	dialog.expense-sheet {
		--sheet-gutter: 1.25rem;
		--sheet-footer-bottom: calc(.75rem + var(--sheet-bottom-safe-area, env(safe-area-inset-bottom)));
		position: fixed;
		inset: auto 0 max(0px, calc(100% - var(--sheet-viewport-bottom, 100%)));
		margin: 0;
		padding: 0;
		width: 100%;
		max-width: none;
		max-height: calc(var(--sheet-viewport-height, 100dvh) - .75rem);
		border: 1px solid var(--color-border);
		border-radius: 1rem 1rem 0 0;
		background: var(--color-surface);
		color: var(--color-text);
		overflow: hidden;
	}

	.expense-sheet[open] { display: flex; flex-direction: column; }
	.expense-sheet::backdrop { background: rgb(0 0 0 / .55); }

	.sheet-heading {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: .75rem;
		padding: .5rem var(--sheet-gutter);
		border-bottom: 1px solid var(--color-divider);
	}

	.sheet-heading h2 { margin: 0; }
	.sheet-close {
		color: inherit;
		background: transparent;
		border: 0;
		border-radius: .4rem;
		font-size: 1.5rem;
		min-width: 44px;
		min-height: 44px;
		cursor: pointer;
	}
	.sheet-close:disabled { cursor: wait; opacity: .65; }

	.sheet-content {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-inline-size: 0;
		min-block-size: 0;
		margin: 0;
		padding: 0;
		border: 0;
	}

	.sheet-body {
		flex: 1;
		min-block-size: 0;
		padding: 1rem var(--sheet-gutter);
		overflow: auto;
		overscroll-behavior: contain;
		scroll-padding-block: .5rem;
	}

	.sheet-footer, .legacy-footer :global(.form-actions) {
		background: var(--color-surface);
		border-top: 1px solid var(--color-divider);
		padding: .75rem var(--sheet-gutter) var(--sheet-footer-bottom);
	}

	.sheet-footer { display: flex; gap: .75rem; align-items: center; flex-wrap: wrap; }

	/* Keep the existing ExpenseForm submit buttons in their form until it supplies a footer. */
	.legacy-footer { padding-bottom: 0; scroll-padding-block-end: calc(4rem + var(--sheet-footer-bottom)); }
	.legacy-footer :global(.form-stack) {
		display: flex;
		flex-direction: column;
		min-height: 100%;
		margin-top: 0;
	}
	.legacy-footer :global(.form-actions) {
		position: sticky;
		bottom: 0;
		margin: auto calc(-1 * var(--sheet-gutter)) 0;
		justify-content: flex-end;
	}

	@media (min-width: 900px) {
		dialog.expense-sheet {
			inset: 0 0 0 auto;
			width: 440px;
			height: 100%;
			max-height: none;
			border-radius: 0;
		}
	}
</style>
