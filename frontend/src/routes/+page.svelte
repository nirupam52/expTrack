<script lang="ts">
	import { flushSync, onMount, tick } from 'svelte';
	import { resolve } from '$app/paths';
	import { bindRequestAccount, HttpError, MutationUnconfirmedError } from '$lib/api/client';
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
		location?: 'filtered' | 'outside-window';
	};
	type View = 'dashboard' | 'history' | 'account';
	type HeldDraft = { draft: ExpenseDraft; editing: Expense | null; uncertain: boolean };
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
	let suspended = $state.raw<HeldDraft | null>(null);
	let recovery: { email: string; entry: HeldDraft } | undefined;
	let openingEntry = false;
	let accountChannel: BroadcastChannel | undefined;
	let addTrigger = $state<HTMLButtonElement>();
	let editOffset: number | undefined;
	let confirmingDelete = $state<Expense | null>(null);
	let deleteTrigger = $state<HTMLButtonElement>();
	let view = $state<View>('dashboard');
	let focusVersion = 0;
	let formDirty = $state(false);
	let accountDirty = $state(false);
	let accountFromHistory = false;
	let savingCurrency = $state(false);
	let savingPassword = $state(false);
	let signingOut = $state(false);
	let busy = $derived(submitting || savingCurrency || savingPassword || signingOut);
	let ready = $derived(!!session && !loading && !loadError);
	let currencyError = $state('');
	let passwordError = $state('');
	let authNotice = $state('');
	let toast = $state<Toast | null>(null);
	let toastSequence = 0;
	let profileMenuOpen = $state(false);
	let profileMenuWrap = $state<HTMLElement | null>(null);
	let profileTrigger = $state<HTMLButtonElement | null>(null);

	onMount(() => {
		if (typeof BroadcastChannel !== 'undefined') {
			accountChannel = new BroadcastChannel('exptrack-account');
			accountChannel.onmessage = checkSession;
		}
		void loadSession();
		return () => {
			accountChannel?.close();
			bindRequestAccount();
		};
	});

	function checkSession() {
		if (session && !loading) void sessionStore.read().catch(() => {});
	}

	function checkVisibleSession() {
		if (document.visibilityState === 'visible') checkSession();
	}

	function endSession() {
		const held = entry && (formDirty || saveUnknown)
			? { draft: entry, editing, uncertain: saveUnknown }
			: suspended;
		recovery = session && held ? { email: session.email, entry: held } : undefined;
		sessionStore.current = null;
		resetSession();
		authNotice = 'Your session ended. Sign in again.';
	}

	function showView(next: View) {
		focusVersion++;
		view = next;
		accountDirty = false;
		if (next !== 'account') accountFromHistory = false;
	}

	function resetSession() {
		bindRequestAccount();
		history.release();
		closeEntry();
		confirmingDelete = null;
		drill = null;
		dashboardData = null;
		suspended = null;
		toast = null;
		loadError = '';
		signOutError = '';
		currencyError = '';
		passwordError = '';
		authNotice = '';
		profileMenuOpen = false;
		showView('dashboard');
	}

	async function loadSession() {
		loading = true;
		resetSession();
		try {
			await sessionStore.load();
			const account = sessionStore.current;
			if (!account) return;
			bindRequestAccount({ email: account.email, onEnded: endSession });
			if (recovery?.email !== account.email) recovery = undefined;
			await ledger.loadCategories();
			if (sessionStore.current && recovery) {
				suspended = recovery.entry;
				recovery = undefined;
			}
		} catch (cause) {
			if (!(cause instanceof HttpError && cause.status === 401)) {
				loadError = 'Unable to load your ledger. Please try again.';
			}
		} finally {
			loading = false;
		}
	}

	async function authenticate({ mode, email, password, defaultCurrency }: AuthSubmission) {
		if (busy || loading) return;
		error = '';
		authNotice = '';
		submitting = true;
		try {
			await sessionStore.authenticate({ mode, email, password, defaultCurrency });
			accountChannel?.postMessage(null);
			await loadSession();
		} catch {
			error = mode === 'register' ? 'Check the account details and try again.' : 'Email or password is incorrect.';
		} finally {
			submitting = false;
		}
	}

	function refreshLedger() {
		dashboardData = null;
		const overview = dashboard?.load();
		const results = history.refresh();
		return view === 'dashboard' ? overview : results;
	}

	async function saveEntry(another: boolean) {
		if (!entry || busy) return false;
		const draft = entry;
		error = '';
		submitting = true;
		const original = editing;
		try {
			const saved = original ? await ledger.update(original.id, draft) : await ledger.add(draft);
			if (!sessionStore.current) {
				if (recovery?.entry.draft === draft) recovery = undefined;
				return false;
			}
			const message = `Saved “${saved.title}” · ${formatCurrency(saved)}`;
			formDirty = false;
			saveUnknown = false;
			if (another) {
				entryStatus = message;
				void refreshLedger();
			} else {
				const offset = editOffset;
				closeEntry();
				const inHistory = view === 'history';
				if (original && inHistory) history.draft.query = history.filters.query;
				const location = inHistory && !history.matchesScope(saved) ? 'filtered' : undefined;
				const toastId = showToast(message, saved, location);
				const refresh = refreshLedger();
				if (original) void restoreExpenseFocus(refresh, saved.id, offset);
				else addTrigger?.focus({ preventScroll: true });
				if (inHistory && !location) void refresh?.then((current) => {
					if (current?.() && !history.failed && toast?.id === toastId &&
						!history.expenses.some(({ id }) => id === saved.id)) {
						toast = { ...toast, location: 'outside-window' };
					}
				});
			}
			return true;
		} catch (cause) {
			if (!sessionStore.current) {
				if (recovery?.entry.draft === draft && cause instanceof MutationUnconfirmedError) recovery.entry.uncertain = true;
				return false;
			}
			if (isBadRequest(cause)) error = cause.detail || 'Check the amount and other expense details.';
			else if (cause instanceof MutationUnconfirmedError) saveUnknown = true;
			else error = 'Could not save the expense. Please try again.';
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

	function finishDelete(result?: 'deleted' | 'absent') {
		confirmingDelete = null;
		closeEntry();
		if (result) showToast(result === 'deleted' ? 'Expense deleted.' : 'Expense is not in your ledger.');
		void restoreExpenseFocus(refreshLedger());
	}

	function cancelDelete(unconfirmed: boolean) {
		if (unconfirmed) {
			finishDelete();
			return;
		}
		confirmingDelete = null;
		deleteTrigger?.focus();
	}

	function isBadRequest(cause: unknown): cause is HttpError & { status: 400 } {
		return cause instanceof HttpError && cause.status === 400;
	}

	function showToast(message: string, expense?: Expense, location?: Toast['location']) {
		const id = ++toastSequence;
		toast = { id, message, expense, location };
		window.setTimeout(() => {
			if (toast?.id === id) toast = null;
		}, 6000);
		return id;
	}

	async function signOut() {
		if (loading || !canLeaveForm()) return;
		signOutError = '';
		signingOut = true;
		try {
			await sessionStore.signOut();
			recovery = undefined;
			resetSession();
			accountChannel?.postMessage(null);
		} catch {
			if (sessionStore.current) signOutError = 'Could not sign out. Please try again.';
		} finally {
			signingOut = false;
		}
	}

	function enterHistory() {
		if (!ready || !canLeaveForm()) return false;
		toast = null;
		showView('history');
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
		const version = focusVersion;
		await tick();
		if (!previous || version !== focusVersion || entry || view !== 'dashboard') return;
		if (isFocusTarget(previous.trigger)) {
			previous.trigger.focus({ preventScroll: true });
			window.scrollTo(0, previous.scroll);
		} else document.getElementById('dashboard-title')?.focus();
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

	function isFocusTarget(node: HTMLElement | null): node is HTMLElement {
		return !!node?.isConnected && node.checkVisibility({ visibilityProperty: true }) &&
			!node.closest('[inert]') && !node.matches(':disabled');
	}

	async function restoreExpenseFocus(
		refresh: ReturnType<typeof refreshLedger>, expenseId?: number, offset?: number
	) {
		const origin = view;
		const version = focusVersion;
		const current = await refresh;
		await tick();
		if (!current?.() || version !== focusVersion || view !== origin || entry || document.querySelector('dialog[open]')) return;
		const inHistory = origin === 'history';
		const heading = document.getElementById(inHistory ? 'history-title' : 'dashboard-title');
		const list = heading?.closest(inHistory ? '.history' : '.dashboard');
		const row = expenseId === undefined ? null : list?.querySelector<HTMLButtonElement>(`[data-expense-id="${expenseId}"]`) ?? null;
		if (isFocusTarget(row)) {
			row.focus({ preventScroll: true });
			if (offset !== undefined) window.scrollBy(0, row.getBoundingClientRect().top - offset);
			else row.scrollIntoView({ block: 'nearest' });
		} else if (isFocusTarget(heading)) heading.focus();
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
		suspended = { draft: { ...entry }, editing, uncertain: true };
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
		saveUnknown = draft.uncertain;
	}

	function requestEntryClose() {
		if (submitting || (formDirty && !window.confirm('Discard the changes to this expense?'))) return;
		closeEntry();
	}

	function openEntry(draft: ExpenseDraft, trigger?: HTMLElement) {
		focusVersion++;
		error = '';
		formDirty = false;
		flushSync(() => { entry = draft; });
		sheet?.open(trigger);
	}

	async function startAddExpense(trigger?: HTMLElement) {
		if (entry || openingEntry || !ready || !canLeaveForm()) return;
		if (suspended) {
			returnToDraft(trigger);
			return;
		}
		const version = focusVersion;
		openingEntry = true;
		try {
			const account = await sessionStore.read();
			if (version !== focusVersion || busy) return;
			toast = null;
			editing = null;
			openEntry({ title: '', amount: '', categoryId: null, date: today(), note: '', currency: account.defaultCurrency }, trigger);
		} catch {
			if (version === focusVersion) showToast('Could not check your default currency. Try again.');
		} finally {
			openingEntry = false;
		}
	}

	function viewDashboard() {
		if (!ready || !canLeaveForm()) return;
		drill = null;
		toast = null;
		if (view === 'history' || accountFromHistory) history.leave();
		showView('dashboard');
	}

	function canLeaveForm() {
		if (busy) return false;
		if (view === 'account') return !accountDirty || window.confirm('Discard the changes to your account settings?');
		return true;
	}

	function openAccountSettings() {
		if (view === 'account' || !ready || !canLeaveForm()) return;
		accountFromHistory = view === 'history';
		toast = null;
		currencyError = '';
		passwordError = '';
		showView('account');
	}

	function closeAccountSettings() {
		if (!canLeaveForm()) return;
		showView(accountFromHistory ? 'history' : 'dashboard');
		void tick().then(() => profileTrigger?.focus());
	}

	async function saveDefaultCurrency(currency: string) {
		if (busy) return false;
		currencyError = '';
		savingCurrency = true;
		try {
			await sessionStore.saveDefaultCurrency(currency);
			return true;
		} catch (cause) {
			if (!sessionStore.current) return false;
			currencyError = isBadRequest(cause) && cause.detail
				? cause.detail
				: 'Could not save the default currency. Please try again.';
			return false;
		} finally {
			savingCurrency = false;
		}
	}

	async function changePassword(passwords: AccountPasswords) {
		if (busy) return false;
		passwordError = '';
		savingPassword = true;
		try {
			await sessionStore.changePassword(passwords);
			resetSession();
			accountChannel?.postMessage(null);
			authNotice = 'Password changed. Sign in again.';
			return true;
		} catch (cause) {
			if (!sessionStore.current) return false;
			if (cause instanceof MutationUnconfirmedError) checkSession();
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
<svelte:document onvisibilitychange={checkVisibleSession} />
<svelte:head><title>ExpTrack</title><meta name="description" content="A private place to record everyday spending." /></svelte:head>

<main class="app" inert={signingOut}>
	<header class="shell-header">
		<a class="brand" href={resolve('/')} onclick={(event) => { if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return; event.preventDefault(); viewDashboard(); }}><span aria-hidden="true">E</span>ExpTrack</a>
		{#if session}
			<nav class="bottom-nav" aria-label="Main navigation">
				<button class:active={view === 'dashboard'} aria-current={view === 'dashboard' ? 'page' : undefined} onclick={viewDashboard} disabled={!ready || savingCurrency || savingPassword}>
					<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="4" y="4" width="16" height="16" rx="4" /></svg>
					Overview
				</button>
				<button class="nav-add" bind:this={addTrigger} disabled={!ready || savingCurrency || savingPassword} onclick={(event) => startAddExpense(event.currentTarget)}>
					<span aria-hidden="true">+</span> Add expense
				</button>
				<button class:active={view === 'history'} aria-current={view === 'history' ? 'page' : undefined} onclick={viewHistory} disabled={!ready || savingCurrency || savingPassword}>
					<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><circle cx="12" cy="12" r="8" /><path d="M12 7v5l3 2" /></svg>
					History
				</button>
			</nav>
			<div class="account-actions">
				<div class="profile-menu-wrap" bind:this={profileMenuWrap} onfocusout={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) closeProfileMenu(); }}>
					<button class="profile-trigger" bind:this={profileTrigger} aria-label="Profile" aria-haspopup="menu" aria-expanded={profileMenuOpen} onclick={() => void toggleProfileMenu()} onkeydown={profileTriggerKeydown} disabled={loading || busy}>{Array.from(session.email)[0]?.toUpperCase()}</button>
					{#if profileMenuOpen}
						<div class="profile-menu" role="menu" tabindex="-1" aria-label="Profile" onkeydown={profileMenuKeydown}>
							{#if ready}<button role="menuitem" onclick={chooseAccountSettings}>Account settings</button>{/if}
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
			<button class="primary" disabled={busy} onclick={loadSession}>Retry</button>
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
								<p class="error" role="alert">{editing
									? 'Save status unknown. You can save these changes again.'
									: 'Save status unknown. Saving again can create a duplicate, even if History does not show the expense.'}</p>
								<button class="quiet" type="button" onclick={checkHistory}>View History (draft kept)</button>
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
			<ExpenseDeleteDialog expense={confirmingDelete} onCancel={cancelDelete} onDone={finishDelete} />
		{/if}
		{#if suspended}<div class="toast"><button id="return-to-draft" class="quiet" onclick={() => returnToDraft()}>Return to draft</button></div>{/if}
		{#if toast}
			<div class="toast">
				<span role="status">{toast.message}</span>
				{#if toast.expense}<button class="quiet" onclick={() => toast?.expense && editExpense(toast.expense, addTrigger)}>Edit</button>{/if}
				{#if toast.location === 'filtered'}
					<p>It doesn't match these filters. <button class="quiet" onclick={() => { toast = null; void history.clear(); }}>Clear filters</button></p>
				{:else if toast.location === 'outside-window'}
					<p>It may be outside the loaded results.</p>
				{/if}
			</div>
		{/if}
	{/if}
</main>
