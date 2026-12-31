<script lang="ts">
	import { tick } from 'svelte';
	import ThemePreference from './ThemePreference.svelte';
	import type { AccountPasswords, Session } from '$lib/api/types';

	let {
		account,
		savingCurrency,
		savingPassword,
		currencyError,
		passwordError,
		onDirty,
		onSaveCurrency,
		onChangePassword,
		onBack,
		onSignOut
	}: {
		account: Session;
		savingCurrency: boolean;
		savingPassword: boolean;
		currencyError: string;
		passwordError: string;
		onDirty: (dirty: boolean) => void;
		onSaveCurrency: (currency: string) => Promise<boolean>;
		onChangePassword: (passwords: AccountPasswords) => Promise<boolean>;
		onBack?: () => void;
		onSignOut?: () => void | Promise<void>;
	} = $props();

	let currencyInput = $state('');
	let currencyInitialized = false;
	let currentPassword = $state('');
	let newPassword = $state('');
	let newPasswordConfirmation = $state('');
	let currencyStatus = $state('');
	let currencyFieldError = $state('');
	let passwordFieldError = $state('');
	let passwordExpanded = $state(false);
	let currentPasswordInput: HTMLInputElement | undefined = $state();

	$effect.pre(() => {
		if (currencyInitialized) return;
		currencyInput = account.defaultCurrency;
		currencyInitialized = true;
	});

	let currencyChanged = $derived(currencyInput.trim().toUpperCase() !== account.defaultCurrency);
	let passwordTyped = $derived(currentPassword !== '' || newPassword !== '' || newPasswordConfirmation !== '');
	let currencyMessage = $derived(currencyError || currencyFieldError);
	let passwordMessage = $derived(passwordError || passwordFieldError);

	$effect(() => {
		onDirty(currencyChanged || passwordTyped);
	});

	function editCurrency() {
		currencyStatus = '';
		currencyFieldError = '';
	}

	function submitCurrency(event: SubmitEvent) {
		event.preventDefault();
		if (savingCurrency) return;
		const normalized = currencyInput.trim().toUpperCase();
		if (!/^[A-Z]{3}$/.test(normalized)) {
			currencyStatus = '';
			currencyFieldError = 'Enter a 3-letter currency code, like USD.';
			return;
		}
		currencyFieldError = '';
		void saveCurrency(normalized);
	}

	async function saveCurrency(currency: string) {
		const saved = await onSaveCurrency(currency);
		if (saved) currencyStatus = 'Default currency saved.';
	}

	async function expandPassword() {
		passwordExpanded = true;
		await tick();
		currentPasswordInput?.focus();
	}

	function submitPassword(event: SubmitEvent) {
		event.preventDefault();
		if (savingPassword) return;
		passwordFieldError = '';
		if (!currentPassword) {
			passwordFieldError = 'Enter your current password.';
			return;
		}
		const codePoints = Array.from(newPassword).length;
		if (codePoints < 15 || codePoints > 64) {
			passwordFieldError = 'New password must be 15 to 64 characters.';
			return;
		}
		if (newPassword !== newPasswordConfirmation) {
			passwordFieldError = 'New password and confirmation do not match.';
			return;
		}
		void onChangePassword({ currentPassword, newPassword, newPasswordConfirmation });
	}

	let createdLabel = $derived(new Intl.DateTimeFormat(undefined, { year: 'numeric', month: 'long', day: 'numeric' })
		.format(new Date(account.createdAt)));
</script>

<section class="account-settings" aria-labelledby="account-title">
	{#if onBack}
		<button class="back" type="button" onclick={onBack}><span aria-hidden="true">‹</span> Back</button>
	{/if}
	<h1 id="account-title">Account</h1>
	<dl class="facts">
		<div><dt>Email</dt><dd>{account.email}</dd></div>
		<div><dt>Created</dt><dd>{createdLabel}</dd></div>
	</dl>

	<ThemePreference />

	<section class="card" aria-labelledby="currency-title">
		<h2 id="currency-title">Default currency</h2>
		<p id="currency-description">Used for new drafts. Saved expenses and open drafts keep theirs.</p>
		<form novalidate onsubmit={submitCurrency}>
			<div class="currency-row">
				<input aria-label="Currency" aria-describedby="currency-description" bind:value={currencyInput}
					oninput={editCurrency} autocapitalize="characters" autocomplete="off" spellcheck={false} required />
				<button class="save" type="submit" aria-label={savingCurrency ? undefined : 'Save default currency'}
					disabled={savingCurrency || savingPassword}>{savingCurrency ? 'Saving…' : 'Save'}</button>
			</div>
			{#if currencyMessage}<p class="error" role="alert">{currencyMessage}</p>{/if}
			{#if currencyStatus}<p class="status-note" role="status">{currencyStatus}</p>{/if}
		</form>
	</section>

	<section class="card" aria-labelledby="password-title">
		<h2 id="password-title">Password</h2>
		<p>Changing it signs out every session, including this one.</p>
		{#if passwordExpanded}
			<form novalidate onsubmit={submitPassword}>
				<label class="field">
					Current password
					<input bind:this={currentPasswordInput} bind:value={currentPassword} type="password" autocomplete="current-password" required />
				</label>
				<label class="field">
					New password
					<input bind:value={newPassword} type="password" autocomplete="new-password" aria-describedby="password-requirement" required />
				</label>
				<p id="password-requirement">Use 15 to 64 characters.</p>
				<label class="field">
					Confirm new password
					<input bind:value={newPasswordConfirmation} type="password" autocomplete="new-password" required />
				</label>
				{#if passwordMessage}<p class="error" role="alert">{passwordMessage}</p>{/if}
				<button class="save" type="submit" disabled={savingCurrency || savingPassword}>{savingPassword ? 'Saving…' : 'Change password'}</button>
			</form>
		{:else}
			<button class="expand" type="button" onclick={expandPassword}>Change password <span aria-hidden="true">›</span></button>
		{/if}
	</section>

	{#if onSignOut}
		<button class="sign-out" type="button" onclick={onSignOut} disabled={savingCurrency || savingPassword}>Sign out</button>
	{/if}
</section>

<style>
	.account-settings {
		max-inline-size: 30rem;
		margin-block-start: 1rem;
	}

	.account-settings h1 {
		font: 400 1.75rem/1.15 Georgia, serif;
		letter-spacing: -.02em;
		margin: 0 0 .5rem;
	}

	.facts {
		margin: 0 0 1rem;
		font-size: .875rem;
	}
	.facts div {
		display: grid;
		grid-template-columns: 4.5rem minmax(0, 1fr);
		gap: .5rem;
		padding-block: .625rem;
		border-bottom: 1px solid var(--color-divider);
	}
	.facts dt { color: var(--color-muted); }
	.facts dd { margin: 0; overflow-wrap: anywhere; }

	.card {
		background: var(--color-surface);
		border: 1px solid var(--color-divider);
		border-radius: .875rem;
		padding: .875rem;
		margin-block-end: .75rem;
	}
	.card h2 {
		font-size: .9375rem;
		letter-spacing: 0;
		margin: 0 0 .25rem;
	}
	.card p {
		color: var(--color-muted);
		font-size: .875rem;
		line-height: 1.4;
		margin: 0;
	}
	.card .error { color: var(--color-danger, light-dark(#9a2e25, #ffaca3)); }
	.card .status-note { color: var(--color-accent); }
	form { display: grid; gap: .75rem; margin-block-start: .75rem; }
	.currency-row { display: grid; gap: .5rem; grid-template-columns: minmax(0, 1fr) auto; }

	.account-settings :is(input, button) {
		font: inherit;
		min-block-size: 44px;
		border-radius: .625rem;
	}
	.account-settings input {
		background: var(--color-surface-raised);
		min-inline-size: 0;
	}
	.account-settings button {
		border: 1px solid var(--color-border);
		background: transparent;
		color: var(--color-accent);
		cursor: pointer;
		font-weight: 700;
		padding-inline: .875rem;
	}
	.account-settings button:disabled { cursor: wait; opacity: .65; }
	.account-settings .back {
		border-color: transparent;
		margin-block-end: .25rem;
		padding-inline: 0 .875rem;
	}
	.account-settings .save {
		justify-self: start;
		background: var(--color-primary);
		border-color: transparent;
		color: var(--color-on-primary, light-dark(#fff, #10211d));
	}
	.expand { margin-block-start: .75rem; }
	.account-settings .sign-out {
		color: var(--color-danger, light-dark(#9a2e25, #ffaca3));
		inline-size: 100%;
	}
</style>
