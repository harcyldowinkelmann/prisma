import assert from 'node:assert/strict';
import { setupComponent } from './component-setup.js';

const reserves = [
  { uuid: 'ef-1', name: 'Emergency Fund', balance_cents: 500000, target_cents: 1200000, is_default: true, active: true },
];
const calls = [];
let emittedChanged = 0;

const reservesVm = setupComponent('../src/components/Reserves.vue', {
  GetReserveOverview: async () => ({
    reserves: [...reserves],
    total_balance_cents: reserves.reduce((sum, r) => sum + r.balance_cents, 0),
    average_monthly_expense_cents: 250000,
    runway_months: 2.0,
    auto_sweep_enabled: true,
    auto_sweep_from_month: '2026-12',
    movements: [],
    closed_months: [],
    income_transfers_by_tx: {},
  }),
  AdjustReserveBalance: async (uuid, balance, note) => {
    calls.push({ fn: 'adjust', uuid, balance, note });
    reserves[0].balance_cents = Math.round(Number(balance) * 100);
    return { amount_cents: 50000, balance_after_cents: reserves[0].balance_cents };
  },
  WithdrawFromReserve: async (uuid, amount, date, category, description, note) => {
    calls.push({ fn: 'withdraw', uuid, amount, date, category, description, note });
    reserves[0].balance_cents -= Math.round(Number(amount) * 100);
    return { id: 'tx-w1', reserve_source: uuid };
  },
  CreateReserve: async (name, initialBalance, target) => {
    calls.push({ fn: 'create', name, initialBalance, target });
    reserves.push({ uuid: 'r-2', name, balance_cents: 0, target_cents: 150000, is_default: false, active: true });
    return reserves[reserves.length - 1];
  },
  SetReserveAutoSweep: async (enabled, fromMonth) => {
    calls.push({ fn: 'autoSweep', enabled, fromMonth });
  },
}, {
  currencyCode: 'BRL',
  refreshKey: 0,
  categories: [{ uuid: 'c1', name: 'Incomes', type: 1 }],
}, event => {
  if (event === 'data-changed') emittedChanged += 1;
});

await reservesVm.loadData();
assert.equal(reservesVm.overview.value.total_balance_cents, 500000);
assert.equal(reservesVm.runwayLabel.value, '2.0 months');

reservesVm.openAdjustDialog(reserves[0]);
reservesVm.adjustDialog.balance = '5500.00';
reservesVm.adjustDialog.note = 'Yield';
await reservesVm.submitAdjustBalance();
assert.equal(calls[0].fn, 'adjust');
assert.equal(reservesVm.overview.value.total_balance_cents, 550000);

reservesVm.openWithdrawDialog(reserves[0]);
reservesVm.withdrawDialog.amount = '500.00';
reservesVm.withdrawDialog.date = '2027-01-05';
await reservesVm.submitWithdraw();
assert.equal(calls[1].fn, 'withdraw');
assert.equal(calls[1].category, 'Incomes');
assert.equal(reservesVm.overview.value.total_balance_cents, 500000);

reservesVm.openCreateDialog();
reservesVm.reserveDialog.name = 'Motorcycle';
reservesVm.reserveDialog.target = '1500.00';
await reservesVm.submitReserveForm();
assert.equal(calls[2].fn, 'create');
assert.equal(emittedChanged, 3);

// Verify Body.vue reserve badge and transfer helpers
const bodyVm = setupComponent('../src/components/Body.vue', {}, {
  title: 'Incomes',
  columnType: 1,
  currencyCode: 'BRL',
  reserves,
  incomeTransfers: { 'tx-salary': 20000 },
  items: [
    { id: 'tx-salary', description: 'Salary', amount_cents: 395142, is_paid: true },
    { id: 'tx-w1', description: 'Withdrawal', amount_cents: 50000, is_paid: true, reserve_source: 'ef-1' },
  ],
});
assert.equal(bodyVm.reserveNameFor('ef-1'), 'Emergency Fund');
assert.equal(bodyVm.transferredAmount({ id: 'tx-salary' }), 20000);
assert.equal(bodyVm.remainingTransferable({ id: 'tx-salary', amount_cents: 395142 }), 375142);

console.log('Reserves tests passed: adjust balance, withdraw to Incomes, create bucket, runway, and Body helpers.');
