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
  const planning = scope.run(() => setupComponent('../src/components/InstallmentPlans.vue', {
    formatLocalDate: localDate,
    GetInstallmentPlans: async () => [{ id: 'plan-1', installments: structuredClone(installments) }],
  }, props));
  await planning.loadPlans();
  assert.equal(planning.plans.value[0].id, 'plan-1');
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
} finally {
  scope.stop();
}

console.log('Installment planning tests passed: grouped rows, protected states, refresh and the guarded edit flow.');
