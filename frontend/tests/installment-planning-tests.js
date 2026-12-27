import assert from 'node:assert/strict';
import { effectScope, reactive } from 'vue';
import { centsToDecimalString, getCurrencySymbol } from '../src/utils/currency.js';
import { formatLocalDate } from '../src/utils/month.js';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  class LocalTestDate extends Date {
    constructor(...args) {
      super(...(args.length ? args : [2027, 1, 15, 12]));
    }
  }
  const localDate = (date = new LocalTestDate()) => formatLocalDate(date);
  const installments = [
    { id: 'past', date: '2027-01-15', amount_cents: 10000, active: true },
    { id: 'today', date: '2027-02-15', amount_cents: 10000, active: true },
    { id: 'paid', date: '2027-03-15', amount_cents: 10000, active: true, is_paid: true },
    { id: 'reconciled', date: '2027-04-15', amount_cents: 10000, active: true, reconciled: true },
    { id: 'archived', date: '2027-05-15', amount_cents: 10000, active: false },
    { id: 'future', date: '2027-06-15', amount_cents: 10000, active: true },
  ].map((row, index) => ({ description: 'Computer', category: 'Fixed Expenses', installments: `${index + 1}/6`, ...row }));
  const props = reactive({ refreshKey: 0, currencyCode: 'USD' });
  const planEvents = [];
  let confirmCalls = 0;
  let allowConfirm = true;
  const bulkCalls = [];
  const archivedPlans = [];
  const planning = scope.run(() => setupComponent('../src/components/InstallmentPlans.vue', {
    confirm: () => { confirmCalls++; return allowConfirm; },
    formatLocalDate: localDate,
    GetInstallmentPlans: async () => [{ id: 'plan-1', installments: structuredClone(installments) }],
    GetCategories: async () => [{ name: 'Fixed Expenses' }, { name: 'Variable Expenses' }],
    GetSettings: async table => ({ subcategories: [{ name: 'Devices' }], payment_methods: [{ name: 'Card' }], tags: [{ name: 'work' }] }[table] || []),
    SetTransactionPaid: async (id, isPaid) => {
      const target = installments.find(item => item.id === id);
      target.is_paid = isPaid;
      if (!isPaid) target.reconciled = false;
    },
    UpdateFutureInstallments: async (...args) => {
      bulkCalls.push(args);
      for (const item of installments) {
        if (item.active && !item.is_paid && !item.reconciled && item.date > '2027-02-15') {
          item.description = args[1];
          item.category = args[2];
          item.subcategory = args[3];
          item.payment_method = args[4];
          item.tags = args[5];
        }
      }
      return 1;
    },
    ArchiveRemainingInstallments: async planId => {
      archivedPlans.push(planId);
      let count = 0;
      for (const item of installments) {
        if (item.active && !item.is_paid && !item.reconciled) {
          item.active = false;
          count++;
        }
      }
      return count;
    },
  }, props, event => planEvents.push(event)));
  await planning.loadPlans();
  assert.equal(planning.plans.value[0].id, 'plan-1');
  assert.equal(planning.futureEditableCount(planning.plans.value[0]), 1);
  assert.equal(planning.archivableCount(planning.plans.value[0]), 3);
  assert.match(planning.planSummary(planning.plans.value[0]), /6 installments .* 1 paid · 4 pending · 1 archived/);
  for (const row of planning.plans.value[0].installments.slice(0, 5)) {
    assert.equal(planning.canEdit(row), false, row.id);
    planning.editInstallment(row);
    assert.equal(planning.editingInstallment.value, null);
  }
  planning.editInstallment(planning.plans.value[0].installments[5]);
  assert.equal(planning.editingInstallment.value.id, 'future');

  const updates = [];
  const events = [];
  const bindings = {
    Date: LocalTestDate,
    formatLocalDate: localDate,
    centsToDecimalString,
    getCurrencySymbol,
    GetCategories: async () => [{ name: 'Fixed Expenses' }],
    GetSettings: async () => [],
    UpdateFutureInstallment: async (...args) => { updates.push(['installment', ...args]); },
    UpdateTransaction: async (...args) => { updates.push(['transaction', ...args]); },
  };
  const modal = scope.run(() => setupComponent('../src/components/TransactionModal.vue', bindings, {
    modelValue: true, transaction: planning.editingInstallment.value, currencyCode: 'USD', editInstallment: true,
  }, event => events.push(event)));
  assert.equal(modal.form.description, 'Computer');
  assert.equal(modal.form.installments, '6/6');
  assert.equal(modal.firstFutureDate(), '2027-02-16');
  assert.equal(modal.installmentOptions.length, 120);
  assert.equal(modal.installmentOptions.at(-1).value, 120);

  modal.form.date = '2027-02-15';
  await modal.save();
  assert.deepEqual(updates, []);
  assert.match(modal.snackbar.text, /date after today/);

  modal.form.date = '2027-06-17';
  modal.form.amount = '115.25';
  modal.form.isPaid = true;
  await modal.save();
  assert.deepEqual(updates[0], ['installment', 'future', 'Computer', '115.25', '2027-06-17', 'Fixed Expenses', '', '', '']);
  assert.deepEqual(events, ['saved', 'update:modelValue']);

  installments[5].is_paid = true;
  props.refreshKey++;
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(planning.canEdit(planning.plans.value[0].installments[5]), false);

  const historyModal = scope.run(() => setupComponent('../src/components/TransactionModal.vue', bindings, {
    modelValue: true, transaction: installments[0], currencyCode: 'USD',
  }));
  await historyModal.save();
  assert.equal(updates[1][0], 'transaction');

  // Re-open future installment as pending, test bulk edit, direct paid toggle, and archive remaining.
  installments[5].is_paid = false;
  await planning.loadPlans();
  await planning.openBulkEdit(planning.plans.value[0]);
  assert.equal(planning.bulkEditDialogOpen.value, true);
  assert.equal(planning.bulkEditTargetCount.value, 1);
  planning.bulkForm.description = '  ';
  await planning.saveBulkEdit();
  assert.match(planning.bulkEditError.value, /required/);
  assert.equal(bulkCalls.length, 0);

  planning.bulkForm.description = 'Work Computer';
  planning.bulkForm.category = 'Variable Expenses';
  planning.bulkForm.subcategory = 'Devices';
  planning.bulkForm.paymentMethod = 'Card';
  planning.bulkForm.tags = ['work'];
  await planning.saveBulkEdit();
  assert.equal(planning.bulkEditDialogOpen.value, false);
  assert.deepEqual(bulkCalls[0], ['plan-1', 'Work Computer', 'Variable Expenses', 'Devices', 'Card', 'work']);
  assert.equal(planning.plans.value[0].installments[5].description, 'Work Computer');

  // Toggle pending installment as paid directly in InstallmentPlans.
  await planning.togglePaid(planning.plans.value[0].installments[0]);
  assert.equal(planning.plans.value[0].installments[0].is_paid, true);

  // Archive remaining pending unreconciled installments (today + future = 2 remaining).
  allowConfirm = false;
  await planning.archiveRemaining(planning.plans.value[0]);
  assert.deepEqual(archivedPlans, []);
  allowConfirm = true;
  await planning.archiveRemaining(planning.plans.value[0]);
  assert.deepEqual(archivedPlans, ['plan-1']);
  assert.equal(planning.archivableCount(planning.plans.value[0]), 0);
  assert.equal(planning.plans.value[0].installments[0].active, true);
  assert.equal(planning.plans.value[0].installments[5].active, false);
  assert.equal(planEvents.filter(e => e === 'data-changed').length, 3);
} finally {
  scope.stop();
}

console.log('Installment planning tests passed: grouped rows, bulk edit, archive remaining, paid toggle, 120-installment limit and guarded edit flow.');
