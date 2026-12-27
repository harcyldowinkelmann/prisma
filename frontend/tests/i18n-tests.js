import assert from 'node:assert/strict';
import { effectScope } from 'vue';
import { formatCurrencyFromCents } from '../src/utils/currency.js';
import { formatDisplayDate, formatMonthYear, formatShortMonthYear, getLocale, setLocale, t } from '../src/utils/i18n.js';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  // Default en-US formatting and translations.
  setLocale('en-US');
  assert.equal(getLocale(), 'en-US');
  assert.equal(formatDisplayDate('2026-12-27'), '12/27/2026');
  assert.equal(formatMonthYear(new Date(2026, 11, 1)), 'December 2026');
  assert.equal(formatShortMonthYear('2026-12'), 'Dec 2026');
  assert.equal(formatCurrencyFromCents(12345, 'USD'), '$123.45');
  assert.equal(t('nav.dashboard'), 'Dashboard');

  // Switching to pt-BR updates date format, currency decimal separator, and translations.
  setLocale('pt-BR');
  assert.equal(getLocale(), 'pt-BR');
  assert.equal(formatDisplayDate('2026-12-27'), '27/12/2026');
  assert.match(formatMonthYear(new Date(2026, 11, 1)), /Dezembro.*2026/i);
  assert.match(formatCurrencyFromCents(12345, 'BRL'), /R\$\s*123,45/);
  assert.equal(t('nav.dashboard'), 'Painel');
  assert.equal(t('planning.editFuture', { count: 3 }), 'Editar Futuras (3)');

  // Unsupported locale falls back to en-US.
  setLocale('xx-YY');
  assert.equal(getLocale(), 'en-US');

  // Settings Language tab loads and persists locale preference.
  let persistedLocale = 'en-US';
  const emitted = [];
  const settings = scope.run(() => setupComponent('../src/components/Settings.vue', {
    GetLocale: async () => persistedLocale,
    SetLocale: async value => { persistedLocale = value; },
  }, {}, (event, payload) => emitted.push([event, payload])));

  settings.activeTab.value = 'language';
  await settings.loadData();
  assert.equal(settings.localeCode.value, 'en-US');

  await settings.saveLocale('pt-BR');
  assert.equal(persistedLocale, 'pt-BR');
  assert.equal(getLocale(), 'pt-BR');
  assert.deepEqual(emitted, [['locale-changed', 'pt-BR']]);
  assert.equal(settings.tabs.value[0].title, 'Colunas');
} finally {
  setLocale('en-US');
  scope.stop();
}

console.log('i18n tests passed: unified dates, locale-aware currency, PT-BR/EN translations, and Settings persistence.');
