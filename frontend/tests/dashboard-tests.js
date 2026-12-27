import assert from 'node:assert/strict';
import { effectScope, reactive } from 'vue';
import { getMonthRange, startOfMonth } from '../src/utils/month.js';
import { setupComponent } from './component-setup.js';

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

  const columnItems = [
    { id: 'paid', is_paid: true, amount_cents: 1000 },
    { id: 'pending', is_paid: false, amount_cents: 750 },
  ];
  const firstColumn = setupComponent('../src/components/Body.vue', {}, { title: 'Incomes', items: columnItems });
  const secondColumn = setupComponent('../src/components/Body.vue', {}, { title: 'Expenses', items: columnItems });
  assert.equal(firstColumn.totalValue.value, 1750);
  firstColumn.paymentFilter.value = 'paid';
  assert.deepEqual(firstColumn.visibleItems.value.map(item => item.id), ['paid']);
  assert.equal(firstColumn.totalValue.value, 1000);
  assert.equal(secondColumn.totalValue.value, 1750);
  firstColumn.paymentFilter.value = 'pending';
  assert.deepEqual(firstColumn.visibleItems.value.map(item => item.id), ['pending']);
  assert.equal(firstColumn.totalValue.value, 750);
  firstColumn.paymentFilter.value = 'all';
  assert.equal(firstColumn.totalValue.value, 1750);

  const column = { uuid: 'expenses', name: 'Fixed Expenses', type: -1 };
  const savedColumns = [];
  const modal = setupComponent('../src/components/CategoryModal.vue', {
    AddCategory: async (...args) => savedColumns.push(['add', ...args]),
    UpdateCategory: async (...args) => savedColumns.push(['update', ...args]),
  }, {}, event => assert.equal(event, 'saved'));
  modal.formRef.value = { validate: async () => ({ valid: true }) };
  modal.open(column);
  assert.equal(modal.form.name, column.name);
  assert.equal(modal.form.type, -1);
  modal.form.name = ' Bills ';
  modal.form.type = 1;
  assert.equal(modal.typeChanged.value, true);
  await modal.save();
  assert.equal(modal.isOpen.value, false);
  assert.deepEqual(savedColumns, [['update', column.uuid, 'Bills', 1]]);
  modal.open();
  assert.equal(modal.form.name, '');
  assert.equal(modal.form.type, -1);
  modal.form.name = 'Travel';
  await modal.save();
  assert.deepEqual(savedColumns[1], ['add', 'Travel', -1]);

  const archived = [];
  let confirmed = false;
  const columnsApp = setupComponent('../src/App.vue', {
    confirm: () => confirmed,
    GetCategories: async () => archived.length ? [] : [column],
    GetTransactions: async () => [],
    GetFinancialMetrics: async () => ({}),
    SoftDeleteCategory: async id => archived.push(id),
  });
  await columnsApp.loadAllData();
  await columnsApp.archiveColumn(column);
  assert.deepEqual(archived, []);
  assert.equal(columnsApp.categories.value[0].uuid, column.uuid);
  confirmed = true;
  await columnsApp.archiveColumn(column);
  assert.deepEqual(archived, [column.uuid]);
  assert.deepEqual(columnsApp.categories.value, []);
  assert.equal(columnsApp.categoryRefreshKey.value, 1);

  let planningColumns = [column];
  let delayPlanningCategories = false;
  let finishOldPlanningRequest;
  const planningProps = reactive({ refreshKey: 0, categoryRefreshKey: 0, currencyCode: 'USD' });
  const planning = scope.run(() => setupComponent('../src/components/Planning.vue', {
    GetCategories: async () => {
      const categories = planningColumns;
      if (delayPlanningCategories) await new Promise(resolve => { finishOldPlanningRequest = resolve; });
      return categories;
    },
    GetSettings: async () => [],
    GetRecurringSchedules: async () => planningColumns.length ? [{ category: column.name }] : [],
    GetBudgetSummaries: async month => planningColumns.length ? [{ month, category: column.name, limit_cents: 1000 }] : [],
    centsToDecimalString: cents => String(cents / 100),
  }, planningProps));
  planning.selectedBudgetMonth.value = new Date(2026, 10, 1);
  await planning.loadPlanningData();
  assert.equal(planning.recurringForm.category, column.name);
  assert.equal(planning.recurringSchedules.value.length, 1);
  assert.equal(planning.budgetSummaries.value.length, 1);
  delayPlanningCategories = true;
  const oldPlanningRequest = planning.loadPlanningData();
  delayPlanningCategories = false;
  planningColumns = [];
  planningProps.categoryRefreshKey++;
  planningProps.refreshKey++;
  await new Promise(resolve => setImmediate(resolve));
  finishOldPlanningRequest();
  await oldPlanningRequest;
  assert.deepEqual(planning.categories.value, []);
  assert.deepEqual(planning.recurringSchedules.value, []);
  assert.deepEqual(planning.budgetSummaries.value, []);
  assert.equal(planning.recurringForm.category, '');
  assert.equal(planning.budgetMonth.value, '2026-11');

  let mountDashboard;
  let unmountDashboard;
  let onRecurringTransactionsGenerated;
  let unsubscribed = false;
  let generatedRows = [];
  const recurringApp = scope.run(() => setupComponent('../src/App.vue', {
    onMounted: callback => { mountDashboard = callback; },
    onUnmounted: callback => { unmountDashboard = callback; },
    EventsOn: (event, callback) => {
      assert.equal(event, 'recurring-transactions-generated');
      onRecurringTransactionsGenerated = callback;
      return () => { unsubscribed = true; };
    },
    GetCategories: async () => [column],
    GetCurrencyCode: async () => 'USD',
    GetTransactions: async () => generatedRows,
    GetFinancialMetrics: async () => ({ paid_expenses_cents: generatedRows.length * 1000 }),
  }));
  recurringApp.selectedMonth.value = new Date(2028, 1, 1);
  mountDashboard();
  const metricsRefreshKey = recurringApp.metricsRefreshKey.value;
  const transactionsRefreshKey = recurringApp.transactionsRefreshKey.value;

  generatedRows = [{ id: 'monthly-occurrence', date: '2028-02-29', category: column.name, amount_cents: 1000 }];
  await onRecurringTransactionsGenerated();
  assert.equal(recurringApp.metricsRefreshKey.value, metricsRefreshKey + 1);
  assert.equal(recurringApp.transactionsRefreshKey.value, transactionsRefreshKey + 1);
  assert.equal(recurringApp.transactionsByCategory.value[column.name][0].id, 'monthly-occurrence');
  assert.equal(recurringApp.dashboardMetrics.value.paid_expenses_cents, 1000);
  assert.equal(recurringApp.selectedMonth.value.getTime(), new Date(2028, 1, 1).getTime());

  unmountDashboard();
  assert.equal(unsubscribed, true);

  // One-click payment toggle in Dashboard (Body + App) and All Transactions.
  const bodyEvents = [];
  const toggleColumn = setupComponent('../src/components/Body.vue', {}, { title: 'Expenses', items: columnItems }, (event, payload) => {
    bodyEvents.push([event, payload.id]);
  });
  toggleColumn.onTogglePaidClick(columnItems[1]);
  assert.deepEqual(bodyEvents, [['request-toggle-paid', 'pending']]);

  let confirmCalls = 0;
  let allowConfirm = false;
  const paidRows = [
    { id: 't-pending', category: 'Fixed Expenses', date: '2026-11-10', amount_cents: 5000, is_paid: false, reconciled: false, active: true },
    { id: 't-reconciled', category: 'Fixed Expenses', date: '2026-11-12', amount_cents: 8000, is_paid: true, reconciled: true, active: true },
  ];
  const toggleApp = scope.run(() => setupComponent('../src/App.vue', {
    confirm: () => { confirmCalls++; return allowConfirm; },
    GetCategories: async () => [{ uuid: 'c1', name: 'Fixed Expenses', type: -1 }],
    GetTransactions: async () => paidRows.map(row => ({ ...row })),
    GetFinancialMetrics: async () => ({
      paid_expenses_cents: paidRows.filter(row => row.is_paid).reduce((sum, row) => sum + row.amount_cents, 0),
    }),
    SetTransactionPaid: async (id, isPaid) => {
      const target = paidRows.find(row => row.id === id);
      target.is_paid = isPaid;
      if (!isPaid) target.reconciled = false;
    },
  }));
  await toggleApp.loadAllData();
  assert.equal(toggleApp.dashboardMetrics.value.paid_expenses_cents, 8000);

  // Pending -> Paid happens in one click without confirmation.
  await toggleApp.toggleTransactionPaid(paidRows[0]);
  assert.equal(confirmCalls, 0);
  assert.equal(paidRows[0].is_paid, true);
  assert.equal(toggleApp.dashboardMetrics.value.paid_expenses_cents, 13000);

  // Reconciled Paid -> Pending requires confirmation.
  await toggleApp.toggleTransactionPaid(paidRows[1]);
  assert.equal(confirmCalls, 1);
  assert.equal(paidRows[1].is_paid, true);
  assert.equal(paidRows[1].reconciled, true);

  allowConfirm = true;
  await toggleApp.toggleTransactionPaid(paidRows[1]);
  assert.equal(confirmCalls, 2);
  assert.equal(paidRows[1].is_paid, false);
  assert.equal(paidRows[1].reconciled, false);
  assert.equal(toggleApp.dashboardMetrics.value.paid_expenses_cents, 5000);

  const txEvents = [];
  let txConfirmCalls = 0;
  let txAllowConfirm = false;
  const txRows = [
    { id: 'tx-1', description: 'Internet', category: 'Fixed Expenses', date: '2026-11-10', amount_cents: 5000, is_paid: false, reconciled: false, active: true },
    { id: 'tx-2', description: 'Rent', category: 'Fixed Expenses', date: '2026-11-05', amount_cents: 90000, is_paid: true, reconciled: true, active: true },
  ];
  const txView = scope.run(() => setupComponent('../src/components/Transactions.vue', {
    confirm: () => { txConfirmCalls++; return txAllowConfirm; },
    GetCategories: async () => [{ uuid: 'c1', name: 'Fixed Expenses', type: -1 }],
    GetTransactionsPage: async () => ({ items: txRows.map(row => ({ ...row })), total_count: txRows.length, page: 1, page_size: 50 }),
    SetTransactionPaid: async (id, isPaid) => {
      const target = txRows.find(row => row.id === id);
      target.is_paid = isPaid;
      if (!isPaid) target.reconciled = false;
    },
  }, { currencyCode: 'USD', refreshKey: 0 }, event => txEvents.push(event)));
  await txView.loadData();
  await txView.togglePaid(txRows[0]);
  assert.equal(txConfirmCalls, 0);
  assert.equal(txRows[0].is_paid, true);
  assert.deepEqual(txEvents, ['data-changed']);

  await txView.togglePaid(txRows[1]);
  assert.equal(txConfirmCalls, 1);
  assert.equal(txRows[1].is_paid, true);
  txAllowConfirm = true;
  await txView.togglePaid(txRows[1]);
  assert.equal(txConfirmCalls, 2);
  assert.equal(txRows[1].is_paid, false);
  assert.equal(txRows[1].reconciled, false);
  assert.deepEqual(txEvents, ['data-changed', 'data-changed']);

  // Dashboard column reordering via move buttons and drag-and-drop.
  let storedColumns = [
    { uuid: 'col-a', name: 'Incomes', type: 1 },
    { uuid: 'col-b', name: 'Fixed Expenses', type: -1 },
    { uuid: 'col-c', name: 'Variable Expenses', type: -1 },
  ];
  let failReorder = false;
  const reorderCalls = [];
  const reorderApp = scope.run(() => setupComponent('../src/App.vue', {
    GetCategories: async () => storedColumns.map(c => ({ ...c })),
    GetTransactions: async () => [],
    GetFinancialMetrics: async () => ({}),
    ReorderCategories: async ids => {
      reorderCalls.push(ids);
      if (failReorder) throw new Error('disk full');
      storedColumns = ids.map(id => storedColumns.find(c => c.uuid === id));
    },
    console: { error() {} },
  }));
  await reorderApp.loadAllData();
  await reorderApp.moveColumn(0, -1); // out of bounds no-op
  assert.equal(reorderCalls.length, 0);

  await reorderApp.moveColumn(2, -1);
  assert.deepEqual(reorderCalls[0], ['col-a', 'col-c', 'col-b']);
  assert.deepEqual(reorderApp.categories.value.map(c => c.uuid), ['col-a', 'col-c', 'col-b']);

  reorderApp.onColumnDragStart('col-b');
  await reorderApp.onColumnDrop('col-a');
  assert.deepEqual(reorderCalls[1], ['col-b', 'col-a', 'col-c']);
  assert.deepEqual(reorderApp.categories.value.map(c => c.uuid), ['col-b', 'col-a', 'col-c']);

  // Failed reorder rolls back optimistic state and sets dashboardError.
  failReorder = true;
  await reorderApp.moveColumn(0, 1);
  assert.deepEqual(reorderApp.categories.value.map(c => c.uuid), ['col-b', 'col-a', 'col-c']);
  assert.match(reorderApp.dashboardError.value, /Could not save the new column order/);
} finally {
  scope.stop();
}

console.log('Dashboard tests passed: monthly filters, stale responses, column actions, reordering, quick paid toggle and recurring generation refreshes.');
