type MinorAmount = { amountMinor: string; fractionDigits: number };

export function formatCurrency({ amountMinor, currency, fractionDigits }: MinorAmount & { currency: string }) {
	const formatter = new Intl.NumberFormat(undefined, {
		style: 'currency',
		currency,
		minimumFractionDigits: fractionDigits,
		maximumFractionDigits: fractionDigits
	});
	const amount = BigInt(amountMinor);
	if (fractionDigits === 0) return formatter.format(amount);

	const scale = 10n ** BigInt(fractionDigits);
	const fraction = new Intl.NumberFormat(undefined, { minimumIntegerDigits: fractionDigits, useGrouping: false }).format(amount % scale);

	return formatter.formatToParts(amount / scale).map((part) => part.type === 'fraction' ? fraction : part.value).join('');
}

export function amountForInput({ amountMinor, fractionDigits }: MinorAmount) {
	if (fractionDigits === 0) return amountMinor;
	const amount = BigInt(amountMinor);
	const scale = 10n ** BigInt(fractionDigits);
	return `${amount / scale}.${(amount % scale).toString().padStart(fractionDigits, '0')}`;
}
