import assert from 'node:assert/strict';
import { effectScope } from 'vue';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  const tenCategories = Array.from({ length: 10 }, (_, index) => ({
    name: `Category ${index + 1}`,
    total_amount_cents: (10 - index) * 1000,
    paid_amount_cents: (10 - index) * 1000,
    pending_amount_cents: 0,
    transaction_count: 1,
    percentage_of_expenses: ((10 - index) / 55) * 100,
  }));
  const tenTags = Array.from({ length: 10 }, (_, index) => ({
    name: `tag-${index + 1}`,
    total_amount_cents: (10 - index) * 1000,
    paid_amount_cents: (10 - index) * 1000,
    pending_amount_cents: 0,
    transaction_count: 1,
    percentage_of_expenses: 15,
  }));

  const calls = [];
  const reports = scope.run(() => setupComponent('../src/components/Reports.vue', {
    GetSpendingReport: async (start, end) => {
      calls.push(['expenses', start, end]);
      return {
        start_date: start,
        end_date: end,
        total_expenses_cents: 55000,
        paid_expenses_cents: 55000,
        pending_expenses_cents: 0,
        transaction_count: 10,
        by_category: tenCategories,
        by_subcategory: [],
        by_payment_method: [],
        by_tag: tenTags,
      };
    },
    GetIncomeReport: async (start, end) => {
      calls.push(['income', start, end]);
      return {
        start_date: start,
        end_date: end,
        total_expenses_cents: 100000,
        paid_expenses_cents: 80000,
        pending_expenses_cents: 20000,
        transaction_count: 2,
        by_category: [
          { name: 'Salary', total_amount_cents: 80000, paid_amount_cents: 80000, pending_amount_cents: 0, transaction_count: 1, percentage_of_expenses: 80 },
          { name: 'Freelance', total_amount_cents: 20000, paid_amount_cents: 0, pending_amount_cents: 20000, transaction_count: 1, percentage_of_expenses: 20 },
        ],
        by_subcategory: [],
        by_payment_method: [],
        by_tag: [],
      };
    },
    GetCashFlowReport: async (start, end) => {
      calls.push(['cashflow', start, end]);
      return {
        start_date: start,
        end_date: end,
        total_income_cents: 500000,
        received_income_cents: 450000,
        pending_income_cents: 50000,
        total_expenses_cents: 320000,
        paid_expenses_cents: 300000,
        pending_expenses_cents: 20000,
        actual_balance_cents: 150000,
        expected_balance_cents: 180000,
        savings_rate: 36,
        has_income: true,
        months: [
          { month: '2026-11', total_income_cents: 200000, total_expenses_cents: 180000, actual_balance_cents: 20000, expected_balance_cents: 20000 },
          { month: '2026-12', total_income_cents: 300000, total_expenses_cents: 140000, actual_balance_cents: 130000, expected_balance_cents: 160000 },
        ],
      };
    },
  }, { currencyCode: 'USD', refreshKey: 0 }));

  // Expenses mode groups categories beyond top 7 into "Other (N)".
  await reports.loadReport();
  assert.equal(reports.chartGroups.value.length, 8);
  assert.equal(reports.chartGroups.value[7].name, 'Other (3)');
  assert.equal(reports.chartGroups.value[7].isOther, true);
  assert.equal(reports.chartGroups.value[7].total_amount_cents, 6000);
  assert.equal(reports.selectedGroups.value.length, 10);

  // Non-additive tags keep top 8 without summing into Other.
  reports.selectedDimension.value = 'by_tag';
  assert.equal(reports.chartGroups.value.length, 8);
  assert.equal(reports.chartGroups.value[7].isOther, undefined);
  assert.equal(reports.chartGroups.value[7].name, 'tag-8');

  // Income mode loads income data and updates labels.
  reports.selectedDimension.value = 'by_category';
  reports.reportMode.value = 'income';
  await reports.loadReport();
  assert.equal(reports.isIncomeMode.value, true);
  assert.equal(reports.settledLabel.value, 'Received');
  assert.equal(reports.headerTitle.value, 'Income Overview');
  assert.equal(reports.chartGroups.value.length, 2);
  assert.equal(reports.summaryCards.value[0].title, 'Total Income');

  // Cash flow mode loads monthly evolution and computes insights & bar widths.
  reports.reportMode.value = 'cashflow';
  await reports.loadReport();
  assert.equal(reports.headerTitle.value, 'Cash Flow & Monthly Trend');
  assert.equal(reports.cashFlowSummaryCards.value[3].value, '36.0%');
  assert.equal(reports.cashFlowBarWidth(300000), 100);
  assert.equal(reports.cashFlowBarWidth(0), 0);
  assert.match(reports.cashFlowInsights.value[0].value, /Dec 2026/);
  assert.match(reports.cashFlowInsights.value[1].value, /Nov 2026/);

  // Recent months preset spans 6 inclusive calendar months.
  const callsBeforePreset = calls.length;
  reports.selectRecentMonths(6);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(calls.length, callsBeforePreset + 1);
  assert.equal(reports.startDate.value.slice(-2), '01');
  assert.ok(reports.startDate.value < reports.endDate.value);
} finally {
  scope.stop();
}

console.log('Reports tests passed: Other grouping, income overview, monthly cash flow evolution, and presets.');
