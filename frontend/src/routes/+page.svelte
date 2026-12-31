<script lang="ts">
	import { flushSync, onMount, tick } from 'svelte';
	import { resolve } from '$app/paths';
	import { HttpError } from '$lib/api/client';
	import type { AccountPasswords, AuthSubmission, Dashboard as DashboardData, Expense, ExpenseDraft } from '$lib/api/types';
	import { ExpenseHistoryState } from '$lib/state/expense-history.svelte';
	import { session as sessionStore } from '$lib/state/session.svelte';
	import { ledger } from '$lib/state/ledger.svelte';
	import AuthForm from '$lib/components/AuthForm.svelte';
	import AccountSettings from '$lib/components/AccountSettings.svelte';
	import Dashboard from '$lib/components/Dashboard.svelte';
	import ExpenseHistory from '$lib/components/ExpenseHistory.svelte';
	import DaybookEntry from '$lib/components/DaybookEntry.svelte';
	import ExpenseSheet from '$lib/components/ExpenseSheet.svelte';
	import ExpenseDeleteDialog from '$lib/components/ExpenseDeleteDialog.svelte';
	import { today } from '$lib/utils/date';
	import { amountForInput, formatCurrency } from '$lib/utils/format-currency';

	type Toast = {
		id: number;
		message: string;
		expense?: Expense;
		filteredOut?: boolean;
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
	let dashboard = $state<Dashboard>();
	let dashboardData = $state.raw<DashboardData | null>(null);
	let drill = $state.raw<{ title: string; scroll: number; trigger: HTMLButtonElement } | null>(null);
	const monthName = new Intl.DateTimeFormat(undefined, { month: 'long', timeZone: 'UTC' });
	let hint = $derived(dashboardData?.currencies.find((item) => item.currency === entry?.currency));
	let quickCategoryIds = $derived(hint?.categories.slice(0, 4).map((category) => category.categoryId));
	let fractionDigits = $derived(editing?.fractionDigits ?? hint?.fractionDigits ??
		dashboardData?.recentExpenses.find((expense) => expense.currency === entry?.currency)?.fractionDigits);
	let saveUnknown = $state(false);
	let entryStatus = $state('');
	let suspended = $state.raw<{ draft: ExpenseDraft; editing: Expense | null } | null>(null);
	let addTrigger = $state<HTMLButtonElement>();
	let editOffset: number | undefined;
	let confirmingDelete = $state<Expense | null>(null);
	let deleteTrigger = $state<HTMLButtonElement>();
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

	async function saveEntry(another: boolean) {
		if (!entry || submitting) return false;
		error = '';
		saveUnknown = false;
		submitting = true;
		const original = editing;
		try {
			const saved = original ? await ledger.update(original.id, entry) : await ledger.add(entry);
			const message = `Saved “${saved.title}” · ${formatCurrency(saved)}`;
			formDirty = false;
			if (another) entryStatus = message;
			else if (original) void finishEdit(saved);
			else {
				closeEntry();
				addTrigger?.focus({ preventScroll: true });
			}
			const filteredOut = view === 'history' && !history.matchesScope(saved);
			if (!another) showToast(message, saved, filteredOut);
			if (!original && view === 'history') {
				if (filteredOut || !history.filters.query) void history.reload();
				else {
					const toastId = toast?.id;
					void history.refreshAround(saved).then((found) => {
						if (found === false && toast && toast.id === toastId) toast = { ...toast, filteredOut: true };
					});
				}
			}
			void dashboard?.load();
			return true;
		} catch (cause) {
			if (isBadRequest(cause)) error = cause.detail || 'Check the amount and other expense details.';
			else saveUnknown = true;
			return false;
		} finally {
			submitting = false;
		}
	}

	function beginDelete() {
		if (!editing) return;
		if (formDirty && !window.confirm('Discard the changes to this expense?')) return;
		confirmingDelete = editing;
	}

	async function finishDelete(deleted: boolean) {
		confirmingDelete = null;
		closeEntry();
		if (deleted) showToast('Expense deleted.');
		if (view === 'history') {
			await history.reload();
			await tick();
			if (view === 'history' && !entry) document.getElementById('history-title')?.focus();
		} else {
			await dashboard?.load();
			await tick();
			if (!entry && view === 'dashboard') document.getElementById('dashboard-title')?.focus();
		}
	}

	function cancelDelete(unconfirmed: boolean) {
		if (unconfirmed) {
			void finishDelete(false);
			return;
		}
		confirmingDelete = null;
		deleteTrigger?.focus();
	}

	function isBadRequest(cause: unknown): cause is HttpError & { status: 400 } {
		return cause instanceof HttpError && cause.status === 400;
	}

	function showToast(message: string, expense?: Expense, filteredOut?: boolean) {
		const id = ++toastSequence;
		toast = { id, message, expense, filteredOut };
		window.setTimeout(() => {
			if (toast?.id === id) toast = null;
		}, 6000);
	}

	async function signOut() {
		if (!canLeaveForm()) return;
		signOutError = '';
		try {
			await sessionStore.signOut();
			history.release();
			drill = null;
			dashboardData = null;
			suspended = null;
			toast = null;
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
		toast = null;
		editing = null;
		formDirty = false;
		accountDirty = false;
		view = 'history';
		return true;
	}

	function viewHistory() {
		if (!enterHistory()) return;
		drill = null;
		void history.open();
		window.scrollTo(0, 0);
	}

	function viewCategoryHistory(categoryId: number, month: string, currency: string, trigger: HTMLButtonElement) {
		const scroll = window.scrollY;
		if (!enterHistory()) return;
		const name = categories.find((category) => category.id === categoryId)?.name ?? 'History';
		drill = { title: `${name} · ${monthName.format(new Date(`${month}-01T00:00:00Z`))}`, scroll, trigger };
		void history.drillDown(categoryId, month, currency);
		void tick().then(() => document.getElementById('history-title')?.focus());
	}

	async function returnToOverview() {
		const previous = drill;
		viewDashboard();
		await tick();
		if (previous) {
			previous.trigger.focus({ preventScroll: true });
			window.scrollTo(0, previous.scroll);
		}
	}

	function editExpense(expense: Expense, trigger?: HTMLElement) {
		if (suspended) {
			returnToDraft();
			return;
		}
		toast = null;
		editing = expense;
		editOffset = trigger?.getBoundingClientRect().top;
		openEntry({ title: expense.title, amount: amountForInput(expense), categoryId: expense.categoryId,
			date: expense.date, note: expense.note ?? '', currency: expense.currency }, trigger);
	}

	async function finishEdit(saved: Expense) {
		const offset = editOffset;
		closeEntry();
		if (view !== 'history') return;
		history.draft.query = history.filters.query;
		const found = await history.refreshAround(saved);
		await tick();
		if (found === undefined || view !== 'history' || entry) return;
		const row = found ? document.querySelector<HTMLButtonElement>(`[data-expense-id="${saved.id}"]`) : null;
		if (row) {
			row.focus({ preventScroll: true });
			if (offset !== undefined) window.scrollBy(0, row.getBoundingClientRect().top - offset);
			else row.scrollIntoView({ block: 'nearest' });
		} else document.getElementById('history-title')?.focus();
	}

	function closeEntry() {
		sheet?.close();
		entry = null;
		editing = null;
		error = '';
		formDirty = false;
		saveUnknown = false;
		entryStatus = '';
	}

	function checkHistory() {
		if (!entry || submitting) return;
		suspended = { draft: { ...entry }, editing };
		closeEntry();
		viewHistory();
		void tick().then(() => document.getElementById('return-to-draft')?.focus());
	}

	function returnToDraft(trigger?: HTMLElement) {
		if (!suspended || !canLeaveForm()) return;
		const draft = suspended;
		suspended = null;
		editing = draft.editing;
		openEntry(draft.draft, trigger ?? addTrigger);
		formDirty = true;
		saveUnknown = true;
	}

	function requestEntryClose() {
		if (submitting || (formDirty && !window.confirm('Discard the changes to this expense?'))) return;
		closeEntry();
	}

	function openEntry(draft: ExpenseDraft, trigger?: HTMLElement) {
		error = '';
		formDirty = false;
		flushSync(() => { entry = draft; });
		sheet?.open(trigger);
	}

	function startAddExpense(trigger?: HTMLElement) {
		if (entry || !session || !canLeaveForm()) return;
		if (suspended) {
			returnToDraft(trigger);
			return;
		}
		toast = null;
		editing = null;
		openEntry({ title: '', amount: '', categoryId: null, date: today(), note: '', currency: session.defaultCurrency }, trigger);
	}

	function viewDashboard() {
		if (!canLeaveForm()) return;
		drill = null;
		toast = null;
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
		toast = null;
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
			drill = null;
			dashboardData = null;
			suspended = null;
			toast = null;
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
				<button class="nav-add" bind:this={addTrigger} disabled={loading || !!loadError} onclick={(event) => startAddExpense(event.currentTarget)}>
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
		{#if view === 'dashboard' || drill}
			<div hidden={view !== 'dashboard'}>
				<Dashboard bind:this={dashboard} onAddExpense={startAddExpense} onEditExpense={editExpense}
					onViewHistory={viewHistory} onViewCategory={viewCategoryHistory} onLoaded={(data) => dashboardData = data} />
			</div>
		{/if}
		{#if view === 'account'}
			<AccountSettings account={session} {savingCurrency} {savingPassword} {currencyError} {passwordError} onDirty={(dirty) => accountDirty = dirty} onSaveCurrency={saveDefaultCurrency} onChangePassword={changePassword} onBack={closeAccountSettings} onSignOut={signOut} />
		{:else if view === 'history'}
			<ExpenseHistory {history} title={drill?.title} onBack={drill ? returnToOverview : undefined} onEdit={editExpense} />
		{/if}
		<ExpenseSheet bind:this={sheet} title={editing ? 'Edit expense' : 'New expense'} busy={submitting} onRequestClose={requestEntryClose}>
			{#if entry}
				<DaybookEntry formId="expense-entry" {categories} bind:draft={() => entry!, (draft) => entry = draft}
					editing={!!editing} {fractionDigits} {quickCategoryIds} busy={submitting}
					amountError={error} status={entryStatus} onDirty={() => { formDirty = true; error = ''; }} onSave={saveEntry}>
					{#snippet recovery()}
						{#if saveUnknown}
							<div>
								<p class="error" role="alert">Save status unknown. Check History before you try again.</p>
								<button class="quiet" type="button" onclick={checkHistory}>Check History (draft kept)</button>
							</div>
						{/if}
					{/snippet}
				</DaybookEntry>
			{/if}
			{#snippet footer()}
				{#if editing}<button class="danger" type="button" bind:this={deleteTrigger} onclick={beginDelete} disabled={submitting}>Delete expense…</button>{/if}
				<button class="primary" type="submit" form="expense-entry" disabled={submitting}>{submitting ? 'Saving…' : editing ? 'Save changes' : 'Save expense'}</button>
				{#if !editing}<button class="quiet" type="submit" form="expense-entry" value="another" disabled={submitting}>Save + another</button>{/if}
			{/snippet}
		</ExpenseSheet>
		{#if confirmingDelete}
			<ExpenseDeleteDialog expense={confirmingDelete} onCancel={cancelDelete} onDeleted={() => void finishDelete(true)} />
		{/if}
		{#if suspended}<div class="toast"><button id="return-to-draft" class="quiet" onclick={() => returnToDraft()}>Return to draft</button></div>{/if}
		{#if toast}
			<div class="toast">
				<span role="status">{toast.message}</span>
				{#if toast.expense}<button class="quiet" onclick={() => toast?.expense && editExpense(toast.expense, addTrigger)}>Edit</button>{/if}
				{#if toast.filteredOut}
					<p>It doesn't match these filters. <button class="quiet" onclick={() => { toast = null; void history.clear(); }}>Clear filters</button></p>
				{/if}
			</div>
		{/if}
	{/if}
</main>
