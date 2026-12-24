import type { Expense } from '$lib/api/types';

type CurrencyAmount = Pick<Expense, 'amountMinor' | 'currency' | 'fractionDigits'>;

function currencyFormatter(currency: string, fractionDigits?: number) {
	return new Intl.NumberFormat(undefined, {
		style: 'currency',
		currency,
		minimumFractionDigits: fractionDigits,
		maximumFractionDigits: fractionDigits
	});
}

export function formatCurrency({ amountMinor, currency, fractionDigits }: CurrencyAmount) {
	const formatter = currencyFormatter(currency, fractionDigits);
	const digits = fractionDigits ?? formatter.resolvedOptions().maximumFractionDigits ?? 2;
	const amount = BigInt(amountMinor);
	if (digits === 0) return formatter.format(amount);

	const scale = 10n ** BigInt(digits);
	const fraction = new Intl.NumberFormat(undefined, { minimumIntegerDigits: digits, useGrouping: false }).format(amount % scale);

	return formatter.formatToParts(amount / scale).map((part) => part.type === 'fraction' ? fraction : part.value).join('');
}

export function amountForInput({ amountMinor, currency, fractionDigits }: CurrencyAmount) {
	const digits = fractionDigits ?? currencyFormatter(currency).resolvedOptions().maximumFractionDigits ?? 2;
	if (digits === 0) return amountMinor;
	const amount = BigInt(amountMinor);
	const scale = 10n ** BigInt(digits);
	return `${amount / scale}.${(amount % scale).toString().padStart(digits, '0')}`;
}
