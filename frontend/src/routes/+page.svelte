<script lang="ts">
	import { flushSync, onMount, tick } from 'svelte';
	import { resolve } from '$app/paths';
	import { HttpError } from '$lib/api/client';
	import type { AccountPasswords, AuthSubmission, Expense, ExpenseDraft } from '$lib/api/types';
	import { ExpenseHistoryState } from '$lib/state/expense-history.svelte';
	import { session as sessionStore } from '$lib/state/session.svelte';
	import { ledger } from '$lib/state/ledger.svelte';
	import AuthForm from '$lib/components/AuthForm.svelte';
	import AccountSettings from '$lib/components/AccountSettings.svelte';
	import Dashboard from '$lib/components/Dashboard.svelte';
	import ExpenseHistory from '$lib/components/ExpenseHistory.svelte';
	import ExpenseForm from '$lib/components/ExpenseForm.svelte';
	import ExpenseSheet from '$lib/components/ExpenseSheet.svelte';
	import { today } from '$lib/utils/date';
	import { amountForInput } from '$lib/utils/format-currency';

	type Toast = {
		id: number;
		kind: 'success' | 'error';
		message: string;
	};
	type View = 'dashboard' | 'history' | 'account';
	const history = new ExpenseHistoryState();

	let session = $derived(sessionStore.current);
	let categories = $derived(ledger.categories);
	let loading = $state(true);
	let submitting = $state(false);
	let loadError = $state('');
	let signOutError = $state('');
	let error = $state('');
	let editing = $state<Expense | null>(null);
	let sheet = $state<ExpenseSheet>();
	let entry = $state<ExpenseDraft | null>(null);
	let view = $state<View>('dashboard');
	let formDirty = $state(false);
	let accountDirty = $state(false);
	let accountFromHistory = false;
	let savingCurrency = $state(false);
	let savingPassword = $state(false);
	let currencyError = $state('');
	let passwordError = $state('');
	let authNotice = $state('');
	let toast = $state<Toast | null>(null);
	let toastSequence = 0;
	let profileMenuOpen = $state(false);
	let profileMenuWrap = $state<HTMLElement | null>(null);
	let profileTrigger = $state<HTMLButtonElement | null>(null);

	onMount(() => {
		void loadSession();
	});

	async function loadSession() {
		loading = true;
		loadError = '';
		try {
			await sessionStore.load();
		} catch {
			loadError = 'Unable to load your ledger. Please try again.';
			loading = false;
			return;
		}
		if (sessionStore.current) {
			try {
				await ledger.loadCategories();
			} catch {
				loadError = 'Unable to load your ledger. Please try again.';
			}
		}
		loading = false;
	}

	async function authenticate({ mode, email, password, defaultCurrency }: AuthSubmission) {
		error = '';
		authNotice = '';
		submitting = true;
		try {
			await sessionStore.authenticate({ mode, email, password, defaultCurrency });
			await loadSession();
		} catch {
			error = mode === 'register' ? 'Check the account details and try again.' : 'Email or password is incorrect.';
		} finally {
			submitting = false;
		}
	}

	async function addExpense(draft: ExpenseDraft) {
		if (submitting) return false;
		error = '';
		submitting = true;
		try {
			await ledger.add(draft);
			formDirty = false;
			return true;
		} catch (cause) {
			error = expenseError(cause, 'Could not save the expense. Please try again.');
			return false;
		} finally {
			submitting = false;
		}
	}

	async function updateExpense(draft: ExpenseDraft) {
		if (!editing || submitting) return false;
		error = '';
		submitting = true;
		try {
			await ledger.update(editing.id, draft);
			formDirty = false;
			return true;
		} catch (cause) {
			error = expenseError(cause, 'Could not update the expense. Please try again.');
			return false;
		} finally {
			submitting = false;
		}
	}

	async function deleteExpense(expense: Expense) {
		try {
			await ledger.remove(expense.id);
			if (editing?.id === expense.id) {
				editing = null;
				error = '';
			}
			showToast('success', 'Expense deleted.');
			return true;
		} catch {
			showToast('error', 'Could not delete the expense. Please try again.');
			return false;
		}
	}

	function isBadRequest(cause: unknown): cause is HttpError & { status: 400 } {
		return cause instanceof HttpError && cause.status === 400;
	}

	function expenseError(cause: unknown, fallback: string) {
		return isBadRequest(cause)
			? `${cause.detail ? `${cause.detail}. ` : ''}Enter a title, positive amount, category, and date.`
			: fallback;
	}

	function showToast(kind: Toast['kind'], message: string) {
		const id = ++toastSequence;
		toast = { id, kind, message };
		window.setTimeout(() => {
			if (toast?.id === id) toast = null;
		}, 5000);
	}

	async function signOut() {
		if (!canLeaveForm()) return;
		signOutError = '';
		try {
			await sessionStore.signOut();
			history.release();
			editing = null;
			view = 'dashboard';
			formDirty = false;
			accountDirty = false;
			authNotice = '';
		} catch {
			signOutError = 'Could not sign out. Please try again.';
		}
	}

	function enterHistory() {
		if (!canLeaveForm()) return false;
		editing = null;
		formDirty = false;
		accountDirty = false;
		view = 'history';
		return true;
	}

	function viewHistory() {
		if (enterHistory()) void history.open();
	}

	function viewCategoryHistory(categoryId: number, month: string, currency: string) {
		if (enterHistory()) void history.drillDown(categoryId, month, currency);
	}

	function editExpense(expense: Expense, trigger?: HTMLElement) {
		editing = expense;
		openEntry({ title: expense.title, amount: amountForInput(expense), categoryId: expense.categoryId,
			date: expense.date, note: expense.note ?? '', currency: expense.currency }, trigger);
	}

	function finishEdit() {
		closeEntry();
		if (view === 'history') void history.resume();
	}

	function closeEntry() {
		sheet?.close();
		entry = null;
		editing = null;
		error = '';
		formDirty = false;
	}

	function requestEntryClose() {
		if (submitting || (formDirty && !window.confirm('Discard the changes to this expense?'))) return;
		if (editing) finishEdit();
		else closeEntry();
	}

	function openEntry(draft: ExpenseDraft, trigger?: HTMLElement) {
		error = '';
		formDirty = false;
		flushSync(() => { entry = draft; });
		sheet?.open(trigger);
	}

	function startAddExpense(trigger?: HTMLElement) {
		if (entry || !session || !canLeaveForm()) return;
		editing = null;
		openEntry({ title: '', amount: '', categoryId: categories[0]?.id ?? null, date: today(), note: '', currency: session.defaultCurrency }, trigger);
	}

	function viewDashboard() {
		if (!canLeaveForm()) return;
		if (view === 'history') history.leave();
		editing = null;
		formDirty = false;
		accountDirty = false;
		view = 'dashboard';
	}

	function canLeaveForm() {
		if (view === 'account') return !accountDirty || window.confirm('Discard the changes to your account settings?');
		return true;
	}

	function openAccountSettings() {
		if (view === 'account') return;
		if (!canLeaveForm()) return;
		accountFromHistory = view === 'history';
		editing = null;
		error = '';
		formDirty = false;
		accountDirty = false;
		currencyError = '';
		passwordError = '';
		view = 'account';
	}

	function closeAccountSettings() {
		if (!canLeaveForm()) return;
		accountDirty = false;
		view = accountFromHistory ? 'history' : 'dashboard';
		void tick().then(() => profileTrigger?.focus());
	}

	async function saveDefaultCurrency(currency: string) {
		currencyError = '';
		savingCurrency = true;
		try {
			await sessionStore.saveDefaultCurrency(currency);
			return true;
		} catch (cause) {
			currencyError = isBadRequest(cause) && cause.detail
				? cause.detail
				: 'Could not save the default currency. Please try again.';
			return false;
		} finally {
			savingCurrency = false;
		}
	}

	async function changePassword(passwords: AccountPasswords) {
		passwordError = '';
		savingPassword = true;
		try {
			await sessionStore.changePassword(passwords);
			history.release();
			view = 'dashboard';
			editing = null;
			formDirty = false;
			accountDirty = false;
			authNotice = 'Password changed. Sign in again.';
			return true;
		} catch (cause) {
			passwordError = isBadRequest(cause) && cause.detail
				? cause.detail
				: 'Could not change the password. Please try again.';
			return false;
		} finally {
			savingPassword = false;
		}
	}

	async function openProfileMenu() {
		if (profileMenuOpen) return;
		profileMenuOpen = true;
		await tick();
		profileMenuWrap?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
	}

	async function toggleProfileMenu() {
		if (profileMenuOpen) {
			closeProfileMenu(true);
			return;
		}
		await openProfileMenu();
	}

	function closeProfileMenu(refocus = false) {
		profileMenuOpen = false;
		if (refocus) profileTrigger?.focus();
	}

	function profileTriggerKeydown(event: KeyboardEvent) {
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			event.preventDefault();
			void openProfileMenu();
		}
	}

	function profileMenuKeydown(event: KeyboardEvent) {
		const items = Array.from(profileMenuWrap?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? []);
		const index = items.indexOf(document.activeElement as HTMLElement);
		if (event.key === 'ArrowDown') {
			event.preventDefault();
			items[(index + 1) % items.length]?.focus();
		} else if (event.key === 'ArrowUp') {
			event.preventDefault();
			items[(index - 1 + items.length) % items.length]?.focus();
		} else if (event.key === 'Escape') {
			event.preventDefault();
			closeProfileMenu(true);
		} else if (event.key === 'Tab') {
			closeProfileMenu();
		}
	}

	function chooseAccountSettings() {
		closeProfileMenu();
		openAccountSettings();
	}

	function chooseSignOut() {
		closeProfileMenu();
		void signOut();
	}

	function handleWindowPointerDown(event: PointerEvent) {
		if (profileMenuOpen && profileMenuWrap && !profileMenuWrap.contains(event.target as Node)) closeProfileMenu();
	}

	function warnBeforeUnload(event: BeforeUnloadEvent) {
		if (!accountDirty) return;
		event.preventDefault();
		event.returnValue = '';
	}
</script>

<svelte:window onpointerdown={handleWindowPointerDown} onbeforeunload={warnBeforeUnload} />
<svelte:head><title>ExpTrack</title><meta name="description" content="A private place to record everyday spending." /></svelte:head>

<main class="app">
	<header class="shell-header">
		<a class="brand" href={resolve('/')} onclick={(event) => { if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return; event.preventDefault(); viewDashboard(); }}><span aria-hidden="true">E</span>ExpTrack</a>
		{#if session}
			<nav class="bottom-nav" aria-label="Main navigation">
				<button class:active={view === 'dashboard'} aria-current={view === 'dashboard' ? 'page' : undefined} onclick={viewDashboard}>
					<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="4" y="4" width="16" height="16" rx="4" /></svg>
					Overview
				</button>
				<button class="nav-add" disabled={loading || !!loadError} onclick={(event) => startAddExpense(event.currentTarget)}>
					<span aria-hidden="true">+</span> Add expense
				</button>
				<button class:active={view === 'history'} aria-current={view === 'history' ? 'page' : undefined} onclick={viewHistory}>
					<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><circle cx="12" cy="12" r="8" /><path d="M12 7v5l3 2" /></svg>
					History
				</button>
			</nav>
			<div class="account-actions">
				<div class="profile-menu-wrap" bind:this={profileMenuWrap} onfocusout={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) closeProfileMenu(); }}>
					<button class="profile-trigger" bind:this={profileTrigger} aria-label="Profile" aria-haspopup="menu" aria-expanded={profileMenuOpen} onclick={() => void toggleProfileMenu()} onkeydown={profileTriggerKeydown}>{Array.from(session.email)[0]?.toUpperCase()}</button>
					{#if profileMenuOpen}
						<div class="profile-menu" role="menu" tabindex="-1" aria-label="Profile" onkeydown={profileMenuKeydown}>
							<button role="menuitem" onclick={chooseAccountSettings}>Account settings</button>
							<button role="menuitem" onclick={chooseSignOut}>Sign out</button>
						</div>
					{/if}
				</div>
				{#if signOutError}<p class="error" role="alert">{signOutError}</p>{/if}
			</div>
		{/if}
	</header>

	{#if loading}
		<p class="status">Loading your ledger…</p>
	{:else if loadError}
		<section class="auth" aria-labelledby="load-error-title">
			<h1 id="load-error-title">Your ledger is unavailable.</h1>
			<p class="error" role="alert">{loadError}</p>
			<button class="primary" onclick={loadSession}>Retry</button>
		</section>
	{:else if !session}
		<AuthForm {submitting} {error} notice={authNotice} onSubmit={authenticate} onModeChange={() => error = ''} />
	{:else}
		{#if view === 'dashboard'}
			<Dashboard onAddExpense={startAddExpense} onViewHistory={viewHistory} onViewCategory={viewCategoryHistory} />
		{:else if view === 'account'}
			<AccountSettings account={session} {savingCurrency} {savingPassword} {currencyError} {passwordError} onDirty={(dirty) => accountDirty = dirty} onSaveCurrency={saveDefaultCurrency} onChangePassword={changePassword} onBack={closeAccountSettings} onSignOut={signOut} />
		{:else}
			<ExpenseHistory {history} onEdit={editExpense} onDelete={deleteExpense} />
		{/if}
		<ExpenseSheet bind:this={sheet} title={editing ? 'Edit expense' : 'New expense'} busy={submitting} onRequestClose={requestEntryClose}>
			{#if entry}
				<p>{entry.currency} · {editing ? 'recorded' : 'captured'}</p>
				<ExpenseForm {categories} initial={entry} {submitting} {error}
					submitLabel={editing ? 'Save changes' : 'Save expense'}
					onCancel={editing ? requestEntryClose : undefined}
					onDirty={() => formDirty = true}
					onSubmit={editing ? async (draft) => {
						if (await updateExpense(draft)) finishEdit();
						return false;
					} : addExpense} />
			{/if}
		</ExpenseSheet>
		{#if toast}<p class:toast-error={toast.kind === 'error'} class="toast" role={toast.kind === 'error' ? 'alert' : 'status'}>{toast.message}</p>{/if}
	{/if}
</main>
