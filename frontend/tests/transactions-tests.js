import assert from 'node:assert/strict';
import { effectScope } from 'vue';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  const rows = [
    { id: 't1', description: 'Flight', category: 'Variable Expenses', subcategory: 'Travel', payment_method: 'Card', tags: 'trip', date: '2027-05-05', amount_cents: 90000, is_paid: false, reconciled: false, active: true },
    { id: 't2', description: 'Hotel', category: 'Variable Expenses', subcategory: 'Travel', payment_method: 'Card', tags: 'trip', date: '2027-05-04', amount_cents: 50000, is_paid: true, reconciled: true, active: true },
    { id: 't3', description: 'Archived', category: 'Variable Expenses', subcategory: 'Food', payment_method: 'Cash', tags: '', date: '2027-05-03', amount_cents: 1200, is_paid: false, reconciled: false, active: false },
  ];
  const filterCalls = [];
  const bulkCalls = [];
  const emitted = [];
  let confirmResult = true;

  const view = scope.run(() => setupComponent('../src/components/Transactions.vue', {
    confirm: () => confirmResult,
    GetCategories: async () => [{ uuid: 'c1', name: 'Variable Expenses', type: -1 }],
    GetSettings: async table => ({
      subcategories: [{ name: 'Travel' }, { name: 'Food' }],
      payment_methods: [{ name: 'Card' }, { name: 'Cash' }],
      tags: [{ name: 'trip' }],
    }[table] || []),
    GetTransactionsPage: async filters => {
      filterCalls.push(filters);
      return { items: rows.map(row => ({ ...row })), total_count: 53, page: filters.page || 1, page_size: filters.page_size || 50 };
    },
    BulkSetTransactionsPaid: async (ids, isPaid) => { bulkCalls.push(['paid', ids, isPaid]); return ids.length; },
    BulkSetTransactionsReconciled: async (ids, reconciled) => { bulkCalls.push(['reconciled', ids, reconciled]); return ids.length; },
    BulkSoftDeleteTransactions: async ids => { bulkCalls.push(['archive', ids]); return ids.length; },
    BulkRestoreTransactions: async ids => { bulkCalls.push(['restore', ids]); return ids.length; },
  }, { currencyCode: 'USD', refreshKey: 0 }, event => emitted.push(event)));

  await view.loadData();
  assert.deepEqual(view.subcategoryOptions.value, ['Travel', 'Food']);
  assert.deepEqual(view.paymentMethodOptions.value, ['Card', 'Cash']);
  assert.deepEqual(view.tagOptions.value, ['trip']);
  assert.equal(view.totalPages.value, 2);
  assert.equal(view.rangeSummary.value, 'Showing 1–3 of 53 transactions');

  // Advanced filter serialization + amount validation.
  view.search.value = 'flight';
  view.selectedSubcategory.value = 'Travel';
  view.selectedPaymentMethod.value = 'Card';
  view.selectedTag.value = 'trip';
  view.selectedStatus.value = 'pending';
  view.minAmount.value = '10.50';
  view.maxAmount.value = '999.99';
  const built = view.buildFilters();
  assert.equal(built.search, 'flight');
  assert.equal(built.subcategory, 'Travel');
  assert.equal(built.payment_method, 'Card');
  assert.equal(built.tag, 'trip');
  assert.equal(built.is_paid, false);
  assert.equal(built.min_amount_cents, 1050);
  assert.equal(built.max_amount_cents, 99999);

  view.minAmount.value = '500';
  view.maxAmount.value = '100';
  assert.throws(() => view.buildFilters(), /Minimum amount cannot exceed/);
  await view.clearFilters();
  assert.equal(view.hasActiveFilters.value, false);

  // Selection and bulk actions.
  view.toggleSelectAllOnPage(true);
  assert.equal(view.allPageSelected.value, true);
  assert.deepEqual(view.selectedActiveIds.value, ['t1', 't2']);
  assert.deepEqual(view.selectedArchivedIds.value, ['t3']);

  await view.bulkSetPaid(true);
  assert.deepEqual(bulkCalls[0], ['paid', ['t1', 't2'], true]);
  assert.equal(view.selectedIds.value.length, 0);

  // Marking reconciled selection pending requires confirmation.
  view.toggleSelectAllOnPage(true);
  confirmResult = false;
  await view.bulkSetPaid(false);
  assert.equal(bulkCalls.length, 1);
  confirmResult = true;
  await view.bulkSetPaid(false);
  assert.deepEqual(bulkCalls[1], ['paid', ['t1', 't2'], false]);

  view.toggleSelectAllOnPage(true);
  await view.bulkSetReconciled(true);
  assert.deepEqual(bulkCalls[2], ['reconciled', ['t1', 't2'], true]);

  view.toggleSelectAllOnPage(true);
  await view.bulkArchive();
  assert.deepEqual(bulkCalls[3], ['archive', ['t1', 't2']]);

  view.toggleSelectAllOnPage(true);
  await view.bulkRestore();
  assert.deepEqual(bulkCalls[4], ['restore', ['t3']]);
  assert.equal(emitted.filter(event => event === 'data-changed').length, 5);
} finally {
  scope.stop();
}

console.log('Transactions tests passed: SQLite advanced filters, pagination, multi-select, and bulk actions.');
