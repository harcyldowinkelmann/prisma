import assert from 'node:assert/strict';
import { effectScope, nextTick } from 'vue';
import { centsToDecimalString } from '../src/utils/currency.js';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  const schedules = [
    {
      uuid: 'active-rule', description: 'Internet', amount_cents: 9000,
      start_date: '2027-05-10', end_date: '', frequency: 'monthly', category: 'Fixed Expenses',
      subcategory: 'Home', payment_method: 'Card', tags: 'House, Telecom', is_paid: false, active: true,
    },
    {
      uuid: 'stopped-rule', description: 'Subscription', amount_cents: 2999,
      start_date: '2027-05-31', end_date: '2028-05-31', frequency: 'monthly', category: 'Fixed Expenses',
      subcategory: '', payment_method: '', tags: '', is_paid: true, active: false,
    },
  ];
  const updates = [];
  const reactions = [];
  const creates = [];
  const generationDates = [];
  let confirmed = false;
  let rejectReactivation = false;
  let dashboardRefreshes = 0;

  const planning = scope.run(() => setupComponent('../src/components/Planning.vue', {
    nextTick,
    centsToDecimalString,
    GetCategories: async () => [{ name: 'Fixed Expenses', type: -1 }],
    GetSettings: async () => [],
    GetBudgetSummaries: async () => [],
    GetRecurringSchedules: async () => structuredClone(schedules),
    GenerateRecurringTransactions: async throughDate => {
      generationDates.push(throughDate);
      return generationDates.length === 1 ? 2 : 0;
    },
    confirm: () => confirmed,
    AddRecurringSchedule: async (...fields) => { creates.push(fields); },
    UpdateRecurringSchedule: async (id, ...fields) => {
      updates.push([id, ...fields]);
      schedules.find(schedule => schedule.uuid === id).description = fields[0];
    },
    ReactivateRecurringSchedule: async id => {
      reactions.push(id);
      if (rejectReactivation) throw new Error('extend the end date before reactivating this rule');
      schedules.find(schedule => schedule.uuid === id).active = true;
    },
    console: { error() {} },
  }, { currencyCode: 'BRL' }, event => {
    assert.equal(event, 'data-changed');
    dashboardRefreshes++;
  }));

  await planning.loadPlanningData();
  assert.deepEqual(planning.recurringSchedules.value.map(rule => rule.active), [true, false]);

  planning.editSchedule(planning.recurringSchedules.value[0]);
  assert.equal(planning.recurringFormPanel.value, 'form');
  assert.equal(planning.recurringForm.amount, '90.00');
  assert.deepEqual(planning.recurringForm.tags, ['House', 'Telecom']);
  planning.recurringForm.description = 'Internet plan';
  planning.recurringForm.amount = '99.99';
  await planning.saveRecurringSchedule();
  assert.deepEqual(updates[0], ['active-rule', 'Internet plan', '99.99', '2027-05-10', '', 'monthly', 'Fixed Expenses', 'Home', 'Card', 'House, Telecom', false]);
  assert.equal(planning.recurringSchedules.value[0].description, 'Internet plan');
  assert.equal(planning.editingScheduleId.value, null);

  planning.editSchedule(planning.recurringSchedules.value[1]);
  assert.equal(planning.recurringForm.isPaid, true);
  assert.equal(planning.recurringForm.endDate, '2028-05-31');
  planning.recurringForm.description = 'Annual subscription';
  planning.recurringForm.frequency = 'yearly';
  await planning.saveRecurringSchedule();
  assert.deepEqual(updates[1], ['stopped-rule', 'Annual subscription', '29.99', '2027-05-31', '2028-05-31', 'yearly', 'Fixed Expenses', '', '', '', true]);
  assert.equal(planning.recurringSchedules.value[1].active, false);

  const stopped = planning.recurringSchedules.value[1];
  await planning.reactivateSchedule(stopped);
  assert.deepEqual(reactions, []);

  confirmed = true;
  rejectReactivation = true;
  await planning.reactivateSchedule(stopped);
  assert.match(planning.errorMessage.value, /extend the end date/);
  assert.equal(planning.recurringSchedules.value[1].active, false);
  assert.equal(dashboardRefreshes, 2);

  rejectReactivation = false;
  await planning.reactivateSchedule(stopped);
  assert.deepEqual(reactions, ['stopped-rule', 'stopped-rule']);
  assert.equal(planning.recurringSchedules.value[1].active, true);
  assert.equal(dashboardRefreshes, 3);

  planning.editSchedule(planning.recurringSchedules.value[0]);
  planning.resetRecurringForm();
  planning.recurringForm.description = 'New rule';
  planning.recurringForm.amount = '7.25';
  await planning.saveRecurringSchedule();
  assert.equal(creates.length, 1);
  assert.deepEqual(creates[0].slice(0, 2), ['New rule', '7.25']);

  assert.equal(planning.generationThroughDate.value, planning.endOfCurrentMonth());
  planning.generationThroughDate.value = '';
  await planning.generateThroughDate();
  assert.deepEqual(generationDates, []);

  planning.generationThroughDate.value = '2028-06-15';
  const refreshesBeforeGeneration = dashboardRefreshes;
  await planning.generateThroughDate();
  assert.deepEqual(generationDates, ['2028-06-15']);
  assert.match(planning.successMessage.value, /2 missing occurrences generated through 2028-06-15/);
  assert.equal(dashboardRefreshes, refreshesBeforeGeneration + 1);

  await planning.generateThroughDate();
  assert.match(planning.successMessage.value, /0 missing occurrences generated through 2028-06-15/);
  assert.equal(dashboardRefreshes, refreshesBeforeGeneration + 1);
} finally {
  scope.stop();
}

console.log('Recurring planning tests passed: rule lifecycle, chosen generation dates and refreshes.');
