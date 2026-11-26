import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { compileScript, parse } from '@vue/compiler-sfc';
import { computed, effectScope, reactive, ref, watch } from 'vue';
import { getMonthRange, startOfMonth } from '../src/utils/month.js';
import { formatCurrencyFromCents } from '../src/utils/currency.js';

// Exercise the compiled component setup with an isolated Wails bridge.
function setupComponent(file, bindings, props = {}, emit = () => {}) {
  const { descriptor } = parse(readFileSync(new URL(file, import.meta.url), 'utf8'));
  const compiled = compileScript(descriptor, { id: file });
  const imports = Object.fromEntries(Object.keys(compiled.imports).map(name => [name, {}]));
  Object.assign(imports, { computed, ref, watch, onMounted: () => {}, getMonthRange, startOfMonth, formatCurrencyFromCents }, bindings);
  const source = compiled.content
    .replace(/^import .* from ['"].*['"];?\r?$/gm, '')
    .replace('export default', 'return');
  const component = new Function(...Object.keys(imports), source)(...Object.values(imports));
  return component.setup(props, { expose() {}, emit });
}

for (const [date, expected] of [
  [new Date(2026, 10, 26), { startDate: '2026-11-01', endDate: '2026-11-30' }],
  [new Date(2026, 11, 31), { startDate: '2026-12-01', endDate: '2026-12-31' }],
  [new Date(2027, 0, 1), { startDate: '2027-01-01', endDate: '2027-01-31' }],
  [new Date(2028, 1, 29), { startDate: '2028-02-01', endDate: '2028-02-29' }],
  [new Date(2027, 1, 28), { startDate: '2027-02-01', endDate: '2027-02-28' }],
]) {
  assert.deepEqual(getMonthRange(date), expected);
}

const scope = effectScope();
try {
  let rows = [
    { id: 'november', category: 'Incomes', date: '2026-11-01', amount_cents: 10000, active: true },
    { id: 'december', category: 'Incomes', date: '2026-12-31', amount_cents: 20000, active: true },
    { id: 'archived', category: 'Incomes', date: '2026-11-30', amount_cents: 30000, active: false },
  ];
  const calls = [];
  const app = scope.run(() => setupComponent('../src/App.vue', {
    GetCategories: async () => [{ name: 'Incomes' }, { name: 'Fixed Expenses' }],
    GetTransactions: async filters => {
      calls.push(['transactions', filters.start_date, filters.end_date]);
      return rows.filter(row => row.active && row.date >= filters.start_date && row.date <= filters.end_date);
    },
    GetFinancialMetrics: async (start, end) => {
      calls.push(['metrics', start, end]);
      return { received_income_cents: rows.filter(row => row.active && row.date >= start && row.date <= end).reduce((total, row) => total + row.amount_cents, 0) };
    },
    SoftDeleteTransaction: async id => { rows.find(row => row.id === id).active = false; },
    RestoreTransaction: async id => { rows.find(row => row.id === id).active = true; },
    confirm: () => true,
  }));
  app.selectedMonth.value = new Date(2026, 10, 1);
  await app.loadAllData();
  assert.deepEqual(app.transactionsByCategory.value.Incomes.map(row => row.id), ['november']);
  assert.equal(app.dashboardMetrics.value.received_income_cents, 10000);
  assert.deepEqual(calls.slice(-2), [
    ['transactions', '2026-11-01', '2026-11-30'],
    ['metrics', '2026-11-01', '2026-11-30'],
  ]);

  // Editing a date moves the record out of the visible month on refresh.
  rows[0] = { ...rows[0], date: '2026-12-01' };
  await app.loadAllData();
  assert.equal(app.transactionsByCategory.value.Incomes, undefined);
  assert.equal(app.dashboardMetrics.value.received_income_cents, 0);
  assert.equal(app.selectedMonth.value.getMonth(), 10);
  await app.restoreTransaction('archived');
  assert.deepEqual(app.transactionsByCategory.value.Incomes.map(row => row.id), ['archived']);
  await app.inactivateTransaction('archived');
  assert.equal(app.transactionsByCategory.value.Incomes, undefined);
  assert.equal(app.selectedMonth.value.getMonth(), 10);

  const props = reactive({ selectedMonth: new Date(2026, 11, 1), metrics: {}, currencyCode: 'USD' });
  const metrics = setupComponent('../src/components/Metrics.vue', {}, props, (event, value) => {
    assert.equal(event, 'update:selectedMonth');
    props.selectedMonth = value;
    app.selectedMonth.value = value;
  });
  metrics.changeMonth(1);
  assert.equal(props.selectedMonth.getFullYear(), 2027);
  assert.equal(props.selectedMonth.getMonth(), 0);
  assert.equal(app.dashboardLoading.value, true);
  assert.equal(Object.keys(app.transactionsByCategory.value).length, 0);
  await app.loadDashboard();
  assert.equal(app.dashboardMetrics.value.received_income_cents, 0);
  metrics.changeMonth(-1);
  await app.loadDashboard();
  assert.equal(app.dashboardMetrics.value.received_income_cents, 30000);
  assert.equal(app.transactionsByCategory.value.Incomes.length, 2);
  metrics.goToCurrentMonth();
  assert.equal(props.selectedMonth.getTime(), startOfMonth(new Date()).getTime());
  await app.loadDashboard();

  // Resolve requests out of order: an old response or error must not replace the current month.
  const pending = [];
  const delayed = scope.run(() => setupComponent('../src/App.vue', {
    GetCategories: async () => [{ name: 'Incomes' }],
    GetTransactions: () => new Promise((resolve, reject) => pending.push({ resolve, reject })),
    GetFinancialMetrics: async () => ({}),
  }));
  const oldRequest = delayed.loadDashboard();
  const currentRequest = delayed.loadDashboard();
  pending[1].resolve([{ id: 'current', category: 'Incomes' }]);
  await currentRequest;
  pending[0].resolve([{ id: 'old', category: 'Incomes' }]);
  await oldRequest;
  assert.equal(delayed.transactionsByCategory.value.Incomes[0].id, 'current');
  const staleError = delayed.loadDashboard();
  const latestRequest = delayed.loadDashboard();
  pending[2].reject(new Error('Stale request failed'));
  await staleError;
  assert.equal(delayed.dashboardLoading.value, true);
  assert.equal(delayed.dashboardError.value, '');
  pending[3].resolve([]);
  await latestRequest;
  assert.equal(delayed.dashboardLoading.value, false);
  assert.equal(Object.keys(delayed.transactionsByCategory.value).length, 0);
} finally {
  scope.stop();
}

console.log('Dashboard tests passed: shared monthly filters, navigation, refreshes and stale responses.');
