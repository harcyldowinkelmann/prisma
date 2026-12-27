import { DEFAULT_LOCALE, getLocale } from './i18n.js';

export function formatCurrencyFromCents(valueCents, currencyCode = 'USD', locale = getLocale()) {
  const numericCents = Number(valueCents);
  const safeCents = Number.isSafeInteger(numericCents) ? numericCents : 0;
  const value = safeCents / 100;
  const activeLocale = locale || DEFAULT_LOCALE;

  try {
    return new Intl.NumberFormat(activeLocale, {
      style: 'currency',
      currency: currencyCode,
    }).format(value);
  } catch {
    return new Intl.NumberFormat(DEFAULT_LOCALE, {
      style: 'currency',
      currency: 'USD',
    }).format(value);
  }
}

export function centsToDecimalString(valueCents) {
  const numericCents = Number(valueCents);
  if (!Number.isSafeInteger(numericCents)) return '';

  const sign = numericCents < 0 ? '-' : '';
  const absoluteCents = Math.abs(numericCents);
  const wholeUnits = Math.floor(absoluteCents / 100);
  const cents = String(absoluteCents % 100).padStart(2, '0');
  return `${sign}${wholeUnits}.${cents}`;
}

export function getCurrencySymbol(currencyCode = 'USD', locale = getLocale()) {
  try {
    const symbolPart = new Intl.NumberFormat(locale || DEFAULT_LOCALE, {
      style: 'currency',
      currency: currencyCode,
      currencyDisplay: 'narrowSymbol',
    }).formatToParts(0).find(part => part.type === 'currency');

    return symbolPart?.value || currencyCode;
  } catch {
    return '$';
  }
}
