<script lang="ts">
	import type { AuthSubmission } from '$lib/api/types';

	const minPasswordLength = 15;
	const maxPasswordLength = 64;
	let { submitting, error, notice = '', onSubmit, onModeChange }: { submitting: boolean; error: string; notice?: string; onSubmit: (submission: AuthSubmission) => void; onModeChange: () => void } = $props();

	let mode = $state<AuthSubmission['mode']>('sign-in');
	let email = $state('');
	let password = $state('');
	let defaultCurrency = $state('USD');
	let showPassword = $state(false);
	let passwordError = $state(false);
	let passwordInput: HTMLInputElement;
	let signInTab: HTMLButtonElement;
	let registerTab: HTMLButtonElement;

	function countCharacters(value: string) {
		let length = 0;
		for (const _ of value) length++;
		return length;
	}

	let passwordLength = $derived(mode === 'register' ? countCharacters(password) : 0);

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (submitting) return;
		if (mode === 'register' && (passwordLength < minPasswordLength || passwordLength > maxPasswordLength)) {
			passwordError = true;
			passwordInput.focus();
			return;
		}
		onSubmit({ mode, email, password, defaultCurrency });
	}

	function selectMode(next: AuthSubmission['mode']) {
		if (submitting || mode === next) return;
		mode = next;
		showPassword = false;
		passwordError = false;
		onModeChange();
	}

	function handleTabKey(event: KeyboardEvent) {
		if (submitting) return;
		let next: AuthSubmission['mode'];
		switch (event.key) {
			case 'Home': next = 'sign-in'; break;
			case 'End': next = 'register'; break;
			case 'ArrowLeft':
			case 'ArrowRight': next = mode === 'sign-in' ? 'register' : 'sign-in'; break;
			default: return;
		}
		event.preventDefault();
		selectMode(next);
		(next === 'sign-in' ? signInTab : registerTab).focus();
	}

	function normalizeCurrency(event: Event & { currentTarget: HTMLInputElement }) {
		const input = event.currentTarget;
		defaultCurrency = input.value.replace(/[a-z]/g, (letter) => letter.toUpperCase());
		if (input.value !== defaultCurrency) {
			const { selectionStart, selectionEnd, selectionDirection } = input;
			input.value = defaultCurrency;
			input.setSelectionRange(selectionStart, selectionEnd, selectionDirection ?? undefined);
		}
	}
</script>

<section class="daybook-auth" aria-labelledby="welcome-title">
	<p class="auth-kicker">Personal expense tracker</p>
	<h1 id="welcome-title">Know where it went.</h1>
	<p class="auth-intro">Private to your account.</p>
	<div class="auth-tabs" role="tablist" aria-label="Access your account">
		<button bind:this={signInTab} id="auth-sign-in" type="button" role="tab" aria-selected={mode === 'sign-in'} aria-controls="auth-panel" tabindex={mode === 'sign-in' ? 0 : -1} aria-disabled={submitting} onclick={() => selectMode('sign-in')} onkeydown={handleTabKey}>Sign in</button>
		<button bind:this={registerTab} id="auth-register" type="button" role="tab" aria-selected={mode === 'register'} aria-controls="auth-panel" tabindex={mode === 'register' ? 0 : -1} aria-disabled={submitting} onclick={() => selectMode('register')} onkeydown={handleTabKey}>Create account</button>
	</div>
	<div id="auth-panel" role="tabpanel" aria-labelledby={mode === 'sign-in' ? 'auth-sign-in' : 'auth-register'}>
		{#if notice}<p class="auth-notice" role="status">{notice}</p>{/if}
		<form aria-busy={submitting} onsubmit={submit}>
			<label class="auth-field">Email <input bind:value={email} type="email" autocomplete="email" required /></label>
			<div class="auth-field">
				<label for="auth-password">Password</label>
				<div class="password-control">
					<input id="auth-password" bind:this={passwordInput} bind:value={password} type={showPassword ? 'text' : 'password'} autocomplete={mode === 'sign-in' ? 'current-password' : 'new-password'} autocapitalize="none" spellcheck={false} aria-invalid={passwordError || undefined} aria-describedby={passwordError ? 'auth-password-error' : mode === 'register' ? 'auth-password-count' : undefined} oninput={() => passwordError = false} required />
					<button type="button" aria-label={showPassword ? 'Hide password' : 'Show password'} onclick={() => showPassword = !showPassword}>{showPassword ? 'Hide' : 'Show'}</button>
				</div>
				{#if mode === 'register'}
					<p id="auth-password-count" class="auth-hint"><span>{minPasswordLength}–{maxPasswordLength} characters</span><span>{passwordLength} / {maxPasswordLength}</span></p>
					{#if passwordError}<p id="auth-password-error" class="auth-error" role="alert">Password must be between {minPasswordLength} and {maxPasswordLength} characters.</p>{/if}
				{/if}
			</div>
			{#if mode === 'register'}
				<label class="auth-field">Default currency <input value={defaultCurrency} oninput={normalizeCurrency} maxlength="3" pattern={'[A-Z]{3}'} title="Three-letter currency code, such as USD" autocapitalize="characters" spellcheck={false} required /></label>
			{/if}
			{#if error && !passwordError}<p class="auth-error" role="alert">{error}</p>{/if}
			<button class="auth-submit" disabled={submitting}>{submitting ? 'Working…' : mode === 'sign-in' ? 'Sign in' : 'Create account'}</button>
		</form>
	</div>
</section>

<style>
	.daybook-auth {
		--auth-ink: var(--color-text, light-dark(#1f2a24, #f5f8f6));
		--auth-muted: var(--color-muted, light-dark(#596357, #a7bbb6));
		--auth-line: var(--color-border, light-dark(#d9d1c0, #3a5751));
		--auth-field: var(--color-surface, light-dark(#fff, #172725));
		--auth-accent: var(--color-accent, light-dark(#1f5a45, #75c6a6));
		--auth-primary: var(--color-primary, light-dark(#1f5a45, #75c6a6));
		--auth-on-primary: var(--color-on-primary, light-dark(#fff, #10211d));
		--auth-chip: var(--color-surface-raised, light-dark(#f2ede2, #203734));
		--auth-error: var(--color-danger, light-dark(#a33a2b, #ffaca3));
		--auth-focus: var(--color-focus, light-dark(#1f5a45, #72a7ff));
		color: var(--auth-ink);
		font-family: var(--font-ui, Inter, system-ui, sans-serif);
		margin: clamp(1.5rem, 5vw, 3.5rem) auto 0;
		max-width: 26rem;
	}
	.daybook-auth .auth-kicker { color: var(--auth-muted); font-size: .6875rem; font-weight: 700; letter-spacing: .16em; margin: 0 0 .5rem; text-transform: uppercase; }
	.daybook-auth h1 { font: 400 clamp(2rem, 9.25vw, 2.5rem)/1.05 var(--font-display, Georgia, serif); letter-spacing: -.025em; margin: 0 0 .5rem; }
	.daybook-auth .auth-intro { color: var(--auth-muted); font-size: .875rem; margin: 0; }
	.auth-tabs { background: var(--auth-chip); border-radius: 999px; display: grid; gap: .125rem; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 1.125rem 0 .875rem; padding: .1875rem; }
	.daybook-auth button { cursor: pointer; font: inherit; }
	.auth-tabs button { background: transparent; border: 0; border-radius: inherit; color: var(--auth-muted); font-size: .8125rem; font-weight: 700; min-height: 2.75rem; padding: .25rem .5rem; }
	.auth-tabs button[aria-selected='true'] { background: var(--auth-field); box-shadow: 0 1px 2px rgb(0 0 0 / .12); color: var(--auth-ink); }
	.auth-tabs button[aria-disabled='true'], .auth-submit:disabled { cursor: wait; }
	.daybook-auth form { display: grid; gap: .875rem; }
	.auth-field { color: var(--auth-muted); display: grid; font-size: .8125rem; font-weight: 600; gap: .375rem; }
	.daybook-auth input { background: var(--auth-field); border: 1px solid var(--auth-line); border-radius: .75rem; color: var(--auth-ink); font: 400 1rem/1.35 var(--font-ui, Inter, system-ui, sans-serif); min-height: 2.875rem; min-width: 0; padding: .625rem .875rem; width: 100%; }
	.daybook-auth :is(button:focus-visible, input:focus) { outline: 2px solid var(--auth-focus); outline-offset: 2px; }
	.password-control { position: relative; }
	.password-control input { padding-inline-end: 4.5rem; }
	.password-control button { background: transparent; border: 0; border-radius: .625rem; color: var(--auth-accent); font-size: .8125rem; font-weight: 700; inset-block: 1px; inset-inline-end: 1px; min-height: 2.75rem; min-width: 3.75rem; position: absolute; }
	.auth-hint { display: flex; flex-wrap: wrap; gap: .25rem 1rem; justify-content: space-between; margin: 0; }
	.auth-hint span:last-child { font-variant-numeric: tabular-nums; }
	.daybook-auth .auth-submit { background: var(--auth-primary); border: 0; border-radius: .875rem; color: var(--auth-on-primary); font-weight: 700; margin-top: .25rem; min-height: 3.25rem; padding: .625rem 1rem; }
	.auth-submit:disabled { opacity: .65; }
	.auth-notice { background: var(--auth-chip); border-radius: .75rem; color: var(--auth-accent); font-size: .875rem; font-weight: 700; margin: 0 0 .875rem; padding: .625rem .75rem; }
	.auth-error { color: var(--auth-error); font-size: .875rem; margin: 0; }
</style>
