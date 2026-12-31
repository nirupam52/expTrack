export function keepTabInDialog(event: KeyboardEvent & { currentTarget: HTMLDialogElement }) {
	if (event.key !== 'Tab' || event.altKey || event.ctrlKey || event.metaKey) return;
	const controls = event.currentTarget.querySelectorAll<HTMLElement>(
		'button, input, select, textarea, a[href], [tabindex]'
	);
	let first: HTMLElement | undefined;
	let last: HTMLElement | undefined;
	for (const control of controls) {
		if (control.tabIndex < 0 || control.matches(':disabled') || !control.getClientRects().length || control.closest('[inert]')) continue;
		first ??= control;
		last = control;
	}
	const active = document.activeElement;
	if (!first || (event.shiftKey ? active === first : active === last)) {
		event.preventDefault();
		(event.shiftKey ? last : first)?.focus();
	}
}
