<template>
  <v-container fluid class="reports-view">
    <v-card rounded="lg" class="report-dashboard">
      <section class="report-overview" aria-label="Financial overview">
      <v-card-title class="report-header d-flex flex-wrap align-center justify-space-between ga-3">
        <div>
          <div class="text-h5 font-weight-bold">{{ headerTitle }}</div>
          <div class="overview-description text-body-2 text-medium-emphasis">
            {{ headerDescription }}
          </div>
        </div>

        <div class="d-flex flex-wrap align-center ga-1">
          <v-btn
            icon="mdi-chevron-left"
            variant="text"
            size="small"
            aria-label="Previous month"
            title="Previous month"
            @click="changeMonth(-1)"
          ></v-btn>
          <v-btn
            prepend-icon="mdi-calendar-today"
            variant="tonal"
            size="small"
            @click="goToCurrentMonth"
          >
            {{ t('metrics.currentMonth') }}
          </v-btn>
          <v-btn
            variant="text"
            size="small"
            @click="selectRecentMonths(6)"
          >
            {{ t('reports.months6') }}
          </v-btn>
          <v-btn
            variant="text"
            size="small"
            @click="selectRecentMonths(12)"
          >
            {{ t('reports.months12') }}
          </v-btn>
          <v-btn
            icon="mdi-chevron-right"
            variant="text"
            size="small"
            aria-label="Next month"
            title="Next month"
            @click="changeMonth(1)"
          ></v-btn>
        </div>
      </v-card-title>

      <v-tabs v-model="reportMode" density="compact" color="primary" class="px-2">
        <v-tab value="expenses" prepend-icon="mdi-cash-minus">{{ t('reports.expensesTab') }}</v-tab>
        <v-tab value="income" prepend-icon="mdi-cash-plus">{{ t('reports.incomeTab') }}</v-tab>
        <v-tab value="cashflow" prepend-icon="mdi-chart-bar">{{ t('reports.cashflowTab') }}</v-tab>
      </v-tabs>
      <v-divider></v-divider>

      <v-card-text class="overview-content">
        <v-sheet color="grey-lighten-4" rounded="lg" class="period-filter">
          <v-row dense align="center" class="period-fields">
            <v-col>
              <v-text-field
                v-model="startDate"
                label="From"
                type="date"
                density="compact"
                variant="outlined"
                bg-color="surface"
                hide-details
              ></v-text-field>
            </v-col>
            <v-col>
              <v-text-field
                v-model="endDate"
                label="To"
                type="date"
                density="compact"
                variant="outlined"
                bg-color="surface"
                hide-details
              ></v-text-field>
            </v-col>
            <v-col>
              <v-btn color="primary" block height="40" :disabled="!hasValidRange" @click="loadReport">
                {{ t('reports.applyPeriod') }}
              </v-btn>
            </v-col>
          </v-row>
        </v-sheet>

        <v-progress-linear v-if="loading" indeterminate color="primary"></v-progress-linear>
        <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact">
          {{ errorMessage }}
        </v-alert>

        <!-- CASH FLOW VIEW -->
        <template v-if="reportMode === 'cashflow'">
          <div class="summary-grid">
            <div v-for="summary in cashFlowSummaryCards" :key="summary.title">
              <v-card :color="summary.color" variant="tonal" class="summary-card fill-height">
                <div class="d-flex align-start justify-space-between">
                  <div>
                    <div class="text-caption text-uppercase font-weight-medium">{{ summary.title }}</div>
                    <div class="summary-value font-weight-bold">{{ summary.value }}</div>
                    <div class="summary-caption text-caption text-medium-emphasis">{{ summary.caption }}</div>
                  </div>
                  <v-avatar class="summary-icon" :color="summary.color" variant="tonal" size="36">
                    <v-icon :icon="summary.icon"></v-icon>
                  </v-avatar>
                </div>
              </v-card>
            </div>
          </div>

          <v-alert
            v-if="!loading && cashFlow.total_income_cents === 0 && cashFlow.total_expenses_cents === 0"
            type="info"
            variant="tonal"
          >
            No active transactions were found in this period.
          </v-alert>

          <div v-else class="report-charts">
            <v-card variant="outlined" rounded="lg" class="chart-card distribution-card">
              <v-card-title class="panel-heading d-flex flex-wrap align-center justify-space-between ga-2">
                <div>
                  <div class="text-h6 font-weight-bold">Monthly Evolution</div>
                  <div class="panel-description text-caption text-medium-emphasis">
                    Income versus expenses for each month in the selected range.
                  </div>
                </div>
                <div class="d-flex align-center ga-3 text-caption">
                  <span class="d-flex align-center ga-1"><span class="legend-dot legend-dot-paid"></span>Income</span>
                  <span class="d-flex align-center ga-1"><span class="legend-dot legend-dot-expense"></span>Expenses</span>
                </div>
              </v-card-title>
              <v-divider></v-divider>

              <v-card-text class="distribution-content">
                <div class="bar-chart" role="img" aria-label="Monthly income versus expenses">
                  <div v-for="month in cashFlow.months" :key="month.month" class="cashflow-row">
                    <div class="d-flex align-center justify-space-between ga-2 mb-1">
                      <span class="text-body-2 font-weight-medium">{{ formatMonthLabel(month.month) }}</span>
                      <div class="text-caption text-no-wrap">
                        <span class="text-success font-weight-medium">{{ formatMoney(month.total_income_cents) }}</span>
                        <span class="mx-1 text-medium-emphasis">/</span>
                        <span class="text-error font-weight-medium">{{ formatMoney(month.total_expenses_cents) }}</span>
                        <v-chip
                          size="x-small"
                          variant="tonal"
                          :color="month.expected_balance_cents >= 0 ? 'success' : 'error'"
                          class="ms-2"
                        >
                          {{ formatSignedMoney(month.expected_balance_cents) }}
                        </v-chip>
                      </div>
                    </div>
                    <div class="cashflow-tracks">
                      <div class="bar-chart-track">
                        <div
                          class="bar-chart-fill"
                          :style="{ width: `${cashFlowBarWidth(month.total_income_cents)}%`, backgroundColor: '#2e7d32' }"
                        ></div>
                      </div>
                      <div class="bar-chart-track">
                        <div
                          class="bar-chart-fill"
                          :style="{ width: `${cashFlowBarWidth(month.total_expenses_cents)}%`, backgroundColor: '#e53935' }"
                        ></div>
                      </div>
                    </div>
                  </div>
                </div>
              </v-card-text>
            </v-card>

            <div class="report-sidebar">
              <v-card variant="outlined" rounded="lg" class="chart-card payment-card">
                <v-card-title class="panel-heading">
                  <div class="text-h6 font-weight-bold">Settled vs Pending</div>
                  <div class="panel-description text-caption text-medium-emphasis">Period realization breakdown.</div>
                </v-card-title>
                <v-card-text class="payment-content d-flex flex-column justify-center ga-3">
                  <div class="d-flex justify-space-between text-body-2">
                    <span class="text-medium-emphasis">Received Income</span>
                    <strong class="text-success">{{ formatMoney(cashFlow.received_income_cents) }}</strong>
                  </div>
                  <div class="d-flex justify-space-between text-body-2">
                    <span class="text-medium-emphasis">Pending Income</span>
                    <strong>{{ formatMoney(cashFlow.pending_income_cents) }}</strong>
                  </div>
                  <v-divider></v-divider>
                  <div class="d-flex justify-space-between text-body-2">
                    <span class="text-medium-emphasis">Paid Expenses</span>
                    <strong class="text-error">{{ formatMoney(cashFlow.paid_expenses_cents) }}</strong>
                  </div>
                  <div class="d-flex justify-space-between text-body-2">
                    <span class="text-medium-emphasis">Pending Expenses</span>
                    <strong>{{ formatMoney(cashFlow.pending_expenses_cents) }}</strong>
                  </div>
                </v-card-text>
              </v-card>

              <v-card variant="outlined" rounded="lg" class="insights-card">
                <v-card-title class="panel-heading">
                  <div class="text-h6 font-weight-bold">Key Insights</div>
                </v-card-title>
                <ul class="insight-list">
                  <li v-for="insight in cashFlowInsights" :key="insight.title" class="insight-item">
                    <v-icon :icon="insight.icon" size="20" color="grey" aria-hidden="true"></v-icon>
                    <div>
                      <div class="insight-title">{{ insight.title }}</div>
                      <div class="insight-value text-medium-emphasis">{{ insight.value }}</div>
                    </div>
                  </li>
                </ul>
              </v-card>
            </div>
          </div>
        </template>

        <!-- EXPENSES / INCOME VIEW -->
        <template v-else>
          <div class="summary-grid">
            <div v-for="summary in summaryCards" :key="summary.title">
              <v-card :color="summary.color" variant="tonal" class="summary-card fill-height">
                <div class="d-flex align-start justify-space-between">
                  <div>
                    <div class="text-caption text-uppercase font-weight-medium">{{ summary.title }}</div>
                    <div class="summary-value font-weight-bold">{{ summary.value }}</div>
                    <div class="summary-caption text-caption text-medium-emphasis">{{ summary.caption }}</div>
                  </div>
                  <v-avatar class="summary-icon" :color="summary.color" variant="tonal" size="36">
                    <v-icon :icon="summary.icon"></v-icon>
                  </v-avatar>
                </div>
              </v-card>
            </div>
          </div>

          <v-alert
            v-if="!loading && report.transaction_count === 0"
            type="info"
            variant="tonal"
          >
            {{ isIncomeMode ? 'No active income was found in this period.' : 'No active expenses were found in this period.' }}
          </v-alert>

          <div v-else class="report-charts">
            <v-card variant="outlined" rounded="lg" class="chart-card distribution-card">
              <v-card-title class="panel-heading d-flex flex-wrap align-center justify-space-between ga-2">
                <div>
                  <div class="text-h6 font-weight-bold">
                    {{ isIncomeMode ? 'Income Distribution' : 'Spending Distribution' }}
                  </div>
                  <div class="panel-description text-caption text-medium-emphasis">
                    {{ isIncomeMode ? 'Ranked from the largest income source to the smallest.' : 'Ranked from the largest expense to the smallest.' }}
                  </div>
                </div>
                <v-chip size="small" color="primary" variant="tonal">
                  {{ selectedDimensionTitle }}
                </v-chip>
              </v-card-title>

              <v-tabs v-model="selectedDimension" density="compact" class="distribution-tabs" show-arrows>
                <v-tab v-for="dimension in dimensions" :key="dimension.value" :value="dimension.value">
                  {{ dimension.title }}
                </v-tab>
              </v-tabs>
              <v-divider></v-divider>

              <v-card-text class="distribution-content">
                <v-alert
                  v-if="selectedDimension === 'by_tag'"
                  type="info"
                  variant="tonal"
                  density="compact"
                  class="mb-4"
                >
                  A transaction with multiple tags appears in every matching tag, so tag shares are not additive.
                </v-alert>

                <div class="bar-chart" role="img" :aria-label="`${isIncomeMode ? 'Income' : 'Expenses'} grouped by ${selectedDimensionTitle}`">
                  <div
                    v-for="(group, index) in chartGroups"
                    :key="group.isOther ? '__other__' : group.name.toLowerCase()"
                    class="bar-chart-row"
                  >
                    <div class="d-flex align-center justify-space-between ga-3 mb-1">
                      <span class="text-body-2 font-weight-medium text-truncate">{{ group.name }}</span>
                      <div class="text-right text-no-wrap">
                        <span class="text-body-2 font-weight-bold">{{ formatMoney(group.total_amount_cents) }}</span>
                        <span class="text-caption text-medium-emphasis ms-2">
                          {{ formatPercentage(group.percentage_of_expenses) }}
                        </span>
                      </div>
                    </div>
                    <div class="bar-chart-track">
                      <div
                        class="bar-chart-fill"
                        :style="{
                          width: `${chartBarWidth(group)}%`,
                          backgroundColor: group.isOther ? '#78909c' : chartColors[index % chartColors.length],
                        }"
                      ></div>
                    </div>
                  </div>
                </div>
              </v-card-text>
            </v-card>

            <div class="report-sidebar">
              <v-card variant="outlined" rounded="lg" class="chart-card payment-card">
                <v-card-title class="panel-heading">
                  <div class="text-h6 font-weight-bold">{{ isIncomeMode ? 'Receipt Status' : 'Payment Status' }}</div>
                  <div class="panel-description text-caption text-medium-emphasis">
                    {{ isIncomeMode ? 'Received versus pending income.' : 'Paid versus pending expenses.' }}
                  </div>
                </v-card-title>
                <v-card-text class="payment-content">
                  <div class="payment-chart-layout">
                    <div class="donut-chart" :style="donutStyle" role="img" :aria-label="paymentChartLabel">
                      <div class="donut-center">
                        <div class="donut-value font-weight-bold">{{ formatPercentage(paidPercentage) }}</div>
                        <div class="text-caption text-medium-emphasis">{{ settledLabel }}</div>
                      </div>
                    </div>

                    <div class="payment-legend">
                      <div class="legend-row">
                        <span class="legend-dot legend-dot-paid"></span>
                        <div>
                          <div class="text-caption text-medium-emphasis">{{ settledLabel }}</div>
                          <div class="font-weight-bold">{{ formatMoney(report.paid_expenses_cents) }}</div>
                        </div>
                      </div>
                      <div class="legend-row">
                        <span class="legend-dot legend-dot-pending"></span>
                        <div>
                          <div class="text-caption text-medium-emphasis">Pending</div>
                          <div class="font-weight-bold">{{ formatMoney(report.pending_expenses_cents) }}</div>
                        </div>
                      </div>
                    </div>
                  </div>
                </v-card-text>
              </v-card>

              <v-card variant="outlined" rounded="lg" class="insights-card">
                <v-card-title class="panel-heading">
                  <div class="text-h6 font-weight-bold">Key Insights</div>
                </v-card-title>
                <ul class="insight-list">
                  <li
                    v-for="insight in insightItems"
                    :key="insight.title"
                    class="insight-item"
                  >
                    <v-icon :icon="insight.icon" size="20" color="grey" aria-hidden="true"></v-icon>
                    <div>
                      <div class="insight-title">{{ insight.title }}</div>
                      <div class="insight-value text-medium-emphasis">{{ insight.value }}</div>
                    </div>
                  </li>
                </ul>
              </v-card>
            </div>
          </div>
        </template>
      </v-card-text>
      </section>

      <!-- DETAILED BREAKDOWN: CASH FLOW -->
      <div v-if="reportMode === 'cashflow' && cashFlow.months.length > 0 && (cashFlow.total_income_cents > 0 || cashFlow.total_expenses_cents > 0)" class="report-details">
        <v-card variant="outlined" rounded="lg">
          <v-card-title class="d-flex flex-wrap align-center justify-space-between ga-2 px-4 pt-4">
            <div>
              <div class="text-h6 font-weight-bold">Monthly Cash Flow Breakdown</div>
              <div class="text-caption text-medium-emphasis">
                Exact income, expenses, actual balance, and expected balance for each month.
              </div>
            </div>
          </v-card-title>

          <div class="report-table mt-2">
            <v-table hover>
              <thead>
                <tr>
                  <th>Month</th>
                  <th class="text-right">Income</th>
                  <th class="text-right">Expenses</th>
                  <th class="text-right">Actual Balance</th>
                  <th class="text-right">Expected Balance</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="month in cashFlow.months" :key="month.month">
                  <td class="font-weight-medium">{{ formatMonthLabel(month.month) }}</td>
                  <td class="text-right text-success">{{ formatMoney(month.total_income_cents) }}</td>
                  <td class="text-right text-error">{{ formatMoney(month.total_expenses_cents) }}</td>
                  <td class="text-right" :class="month.actual_balance_cents >= 0 ? 'text-success' : 'text-error'">
                    {{ formatMoney(month.actual_balance_cents) }}
                  </td>
                  <td class="text-right font-weight-bold" :class="month.expected_balance_cents >= 0 ? 'text-success' : 'text-error'">
                    {{ formatMoney(month.expected_balance_cents) }}
                  </td>
                </tr>
              </tbody>
            </v-table>
          </div>
        </v-card>
      </div>

      <!-- DETAILED BREAKDOWN: EXPENSES / INCOME -->
      <div v-else-if="reportMode !== 'cashflow' && report.transaction_count > 0" class="report-details">
        <v-card variant="outlined" rounded="lg">
          <v-card-title class="d-flex flex-wrap align-center justify-space-between ga-2 px-4 pt-4">
            <div>
              <div class="text-h6 font-weight-bold">Detailed Breakdown</div>
              <div class="text-caption text-medium-emphasis">
                Exact {{ settledLabel.toLowerCase() }}, pending, total, and share values for each {{ selectedDimensionTitle.toLowerCase() }}.
              </div>
            </div>
          </v-card-title>

          <div class="report-table mt-2">
            <v-table hover>
              <thead>
                <tr>
                  <th>{{ selectedDimensionTitle }}</th>
                  <th class="text-right">Transactions</th>
                  <th class="text-right">{{ settledLabel }}</th>
                  <th class="text-right">Pending</th>
                  <th class="text-right">Total</th>
                  <th style="min-width: 150px;">Share</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="group in selectedGroups" :key="group.name.toLowerCase()">
                  <td class="font-weight-medium">{{ group.name }}</td>
                  <td class="text-right">{{ group.transaction_count }}</td>
                  <td class="text-right">{{ formatMoney(group.paid_amount_cents) }}</td>
                  <td class="text-right">{{ formatMoney(group.pending_amount_cents) }}</td>
                  <td class="text-right font-weight-bold">{{ formatMoney(group.total_amount_cents) }}</td>
                  <td>
                    <div class="d-flex align-center ga-2">
                      <v-progress-linear
                        :model-value="Math.min(Number(group.percentage_of_expenses) || 0, 100)"
                        color="primary"
                        rounded
                      ></v-progress-linear>
                      <span class="text-caption share-value">{{ formatPercentage(group.percentage_of_expenses) }}</span>
                    </div>
                  </td>
                </tr>
              </tbody>
            </v-table>
          </div>
        </v-card>
      </div>
    </v-card>
  </v-container>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue';
import { GetCashFlowReport, GetIncomeReport, GetSpendingReport } from '../../wailsjs/go/main/App';
import { formatCurrencyFromCents } from '../utils/currency';
import { formatShortMonthYear, t } from '../utils/i18n';

const props = defineProps({
  currencyCode: {
    type: String,
    default: 'USD',
  },
  refreshKey: {
    type: Number,
    default: 0,
  },
});

const dimensions = [
  { value: 'by_category', title: 'Category', heading: 'Category' },
  { value: 'by_subcategory', title: 'Subcategory', heading: 'Subcategory' },
  { value: 'by_payment_method', title: 'Payment Method', heading: 'Payment Method' },
  { value: 'by_tag', title: 'Tags', heading: 'Tag' },
];

const currentRange = monthRange(new Date());
const reportMode = ref('expenses');
const startDate = ref(currentRange.startDate);
const endDate = ref(currentRange.endDate);
const selectedDimension = ref('by_category');
const loading = ref(false);
const errorMessage = ref('');
const report = ref(emptyReport(currentRange.startDate, currentRange.endDate));
const cashFlow = ref(emptyCashFlow(currentRange.startDate, currentRange.endDate));
let reportRequestId = 0;

const isIncomeMode = computed(() => reportMode.value === 'income');
const settledLabel = computed(() => (isIncomeMode.value ? t('reports.received') : t('column.paid')));
const headerTitle = computed(() => {
  if (reportMode.value === 'income') return t('reports.incomeOverview');
  if (reportMode.value === 'cashflow') return t('reports.cashflowOverview');
  return t('reports.spendingOverview');
});
const headerDescription = computed(() => {
  if (reportMode.value === 'income') return 'Track where your income came from and how much has been received.';
  if (reportMode.value === 'cashflow') return 'Compare income, expenses, and net balances month by month.';
  return 'Understand how much you spent and which expenses had the greatest impact.';
});

const hasValidRange = computed(() => (
  /^\d{4}-\d{2}-\d{2}$/.test(startDate.value)
  && /^\d{4}-\d{2}-\d{2}$/.test(endDate.value)
  && startDate.value <= endDate.value
));

const selectedGroups = computed(() => report.value[selectedDimension.value] || []);
const selectedDimensionTitle = computed(() => (
  dimensions.find(dimension => dimension.value === selectedDimension.value)?.heading || 'Group'
));

const chartColors = [
  '#1565c0',
  '#00897b',
  '#f9a825',
  '#8e24aa',
  '#e53935',
  '#5e35b1',
  '#43a047',
  '#fb8c00',
];

const chartGroups = computed(() => {
  const groups = selectedGroups.value;
  if (groups.length <= 8) return groups;
  if (selectedDimension.value === 'by_tag') return groups.slice(0, 8);

  const top = groups.slice(0, 7);
  const rest = groups.slice(7);
  const other = rest.reduce((acc, item) => ({
    name: `Other (${rest.length})`,
    total_amount_cents: acc.total_amount_cents + (Number(item.total_amount_cents) || 0),
    paid_amount_cents: acc.paid_amount_cents + (Number(item.paid_amount_cents) || 0),
    pending_amount_cents: acc.pending_amount_cents + (Number(item.pending_amount_cents) || 0),
    transaction_count: acc.transaction_count + (Number(item.transaction_count) || 0),
    percentage_of_expenses: acc.percentage_of_expenses + (Number(item.percentage_of_expenses) || 0),
    isOther: true,
  }), {
    name: `Other (${rest.length})`,
    total_amount_cents: 0,
    paid_amount_cents: 0,
    pending_amount_cents: 0,
    transaction_count: 0,
    percentage_of_expenses: 0,
    isOther: true,
  });
  return [...top, other];
});

const largestGroup = computed(() => selectedGroups.value[0] || null);
const totalExpenses = computed(() => Number(report.value.total_expenses_cents) || 0);
const paidPercentage = computed(() => (
  totalExpenses.value > 0
    ? (Number(report.value.paid_expenses_cents) || 0) / totalExpenses.value * 100
    : 0
));
const pendingPercentage = computed(() => (
  totalExpenses.value > 0
    ? (Number(report.value.pending_expenses_cents) || 0) / totalExpenses.value * 100
    : 0
));
const averageExpense = computed(() => (
  report.value.transaction_count > 0
    ? Math.round(totalExpenses.value / report.value.transaction_count)
    : 0
));
const donutStyle = computed(() => {
  if (totalExpenses.value <= 0) {
    return { background: '#e0e0e0' };
  }
  const paid = Math.min(Math.max(paidPercentage.value, 0), 100);
  return {
    background: `conic-gradient(#2e7d32 0 ${paid}%, #fb8c00 ${paid}% 100%)`,
  };
});
const paymentChartLabel = computed(() => (
  `${formatPercentage(paidPercentage.value)} ${settledLabel.value.toLowerCase()} and ${formatPercentage(pendingPercentage.value)} pending`
));
const insightItems = computed(() => [
  {
    title: `Largest ${selectedDimensionTitle.value}`,
    value: largestGroup.value
      ? `${largestGroup.value.name} · ${formatMoney(largestGroup.value.total_amount_cents)}`
      : (isIncomeMode.value ? 'No income data' : 'No expense data'),
    icon: 'mdi-chart-timeline-variant-shimmer',
  },
  {
    title: 'Average per Transaction',
    value: formatMoney(averageExpense.value),
    icon: 'mdi-calculator-variant-outline',
  },
  {
    title: isIncomeMode.value ? 'Receipt Completion' : 'Payment Completion',
    value: `${formatPercentage(paidPercentage.value)} of ${isIncomeMode.value ? 'income received' : 'expenses paid'}`,
    icon: 'mdi-check-circle-outline',
  },
]);

const summaryCards = computed(() => [
  {
    title: isIncomeMode.value ? t('reports.totalIncome') : t('reports.totalExpenses'),
    value: formatMoney(report.value.total_expenses_cents),
    color: isIncomeMode.value ? 'success' : 'error',
    icon: isIncomeMode.value ? 'mdi-cash-plus' : 'mdi-cash-minus',
    caption: isIncomeMode.value ? 'Received and pending income' : 'Paid and pending expenses',
  },
  {
    title: settledLabel.value,
    value: formatMoney(report.value.paid_expenses_cents),
    color: 'success',
    icon: 'mdi-check-circle-outline',
    caption: `${formatPercentage(paidPercentage.value)} of total`,
  },
  {
    title: 'Pending',
    value: formatMoney(report.value.pending_expenses_cents),
    color: 'warning',
    icon: 'mdi-clock-alert-outline',
    caption: `${formatPercentage(pendingPercentage.value)} of total`,
  },
  {
    title: 'Transactions',
    value: String(report.value.transaction_count || 0),
    color: 'primary',
    icon: 'mdi-receipt-text-outline',
    caption: isIncomeMode.value ? 'Active income entries in this period' : 'Active expenses in this period',
  },
]);

const cashFlowSummaryCards = computed(() => [
  {
    title: 'Total Income',
    value: formatMoney(cashFlow.value.total_income_cents),
    color: 'success',
    icon: 'mdi-cash-plus',
    caption: `Received: ${formatMoney(cashFlow.value.received_income_cents)}`,
  },
  {
    title: 'Total Expenses',
    value: formatMoney(cashFlow.value.total_expenses_cents),
    color: 'error',
    icon: 'mdi-cash-minus',
    caption: `Paid: ${formatMoney(cashFlow.value.paid_expenses_cents)}`,
  },
  {
    title: 'Expected Balance',
    value: formatMoney(cashFlow.value.expected_balance_cents),
    color: cashFlow.value.expected_balance_cents >= 0 ? 'primary' : 'error',
    icon: 'mdi-scale-balance',
    caption: `Actual: ${formatMoney(cashFlow.value.actual_balance_cents)}`,
  },
  {
    title: 'Savings Rate',
    value: cashFlow.value.has_income ? formatPercentage(cashFlow.value.savings_rate) : 'N/A',
    color: 'surface-variant',
    icon: 'mdi-piggy-bank-outline',
    caption: 'Expected net / total income',
  },
]);

const cashFlowInsights = computed(() => {
  const months = cashFlow.value.months || [];
  if (!months.length) {
    return [
      { title: 'Best Month', value: 'No data', icon: 'mdi-trending-up' },
      { title: 'Highest Expense Month', value: 'No data', icon: 'mdi-trending-down' },
      { title: 'Average Monthly Net', value: formatMoney(0), icon: 'mdi-calculator-variant-outline' },
    ];
  }
  const bestMonth = months.reduce((best, item) => (
    item.expected_balance_cents > best.expected_balance_cents ? item : best
  ), months[0]);
  const highestExpense = months.reduce((highest, item) => (
    item.total_expenses_cents > highest.total_expenses_cents ? item : highest
  ), months[0]);
  const averageNet = Math.round(cashFlow.value.expected_balance_cents / months.length);
  return [
    {
      title: 'Best Month',
      value: `${formatMonthLabel(bestMonth.month)} · ${formatSignedMoney(bestMonth.expected_balance_cents)}`,
      icon: 'mdi-trending-up',
    },
    {
      title: 'Highest Expense Month',
      value: `${formatMonthLabel(highestExpense.month)} · ${formatMoney(highestExpense.total_expenses_cents)}`,
      icon: 'mdi-trending-down',
    },
    {
      title: 'Average Monthly Net',
      value: formatSignedMoney(averageNet),
      icon: 'mdi-calculator-variant-outline',
    },
  ];
});

function emptyReport(rangeStart, rangeEnd) {
  return {
    start_date: rangeStart,
    end_date: rangeEnd,
    total_expenses_cents: 0,
    paid_expenses_cents: 0,
    pending_expenses_cents: 0,
    transaction_count: 0,
    by_category: [],
    by_subcategory: [],
    by_payment_method: [],
    by_tag: [],
  };
}

function emptyCashFlow(rangeStart, rangeEnd) {
  return {
    start_date: rangeStart,
    end_date: rangeEnd,
    total_income_cents: 0,
    received_income_cents: 0,
    pending_income_cents: 0,
    total_expenses_cents: 0,
    paid_expenses_cents: 0,
    pending_expenses_cents: 0,
    actual_balance_cents: 0,
    expected_balance_cents: 0,
    savings_rate: 0,
    has_income: false,
    months: [],
  };
}

function formatDate(date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function monthRange(date) {
  const start = new Date(date.getFullYear(), date.getMonth(), 1);
  const end = new Date(date.getFullYear(), date.getMonth() + 1, 0);
  return { startDate: formatDate(start), endDate: formatDate(end) };
}

function formatMonthLabel(yearMonth) {
  return formatShortMonthYear(yearMonth);
}

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function formatSignedMoney(valueCents) {
  const numeric = Number(valueCents) || 0;
  return numeric > 0 ? `+${formatMoney(numeric)}` : formatMoney(numeric);
}

function formatPercentage(value) {
  return `${Number(value || 0).toFixed(1)}%`;
}

function chartBarWidth(group) {
  const maximum = Math.max(
    ...chartGroups.value.map(item => Number(item.total_amount_cents) || 0),
    1,
  );
  return Math.max((Number(group.total_amount_cents) || 0) / maximum * 100, 2);
}

function cashFlowBarWidth(amountCents) {
  const numeric = Number(amountCents) || 0;
  if (numeric <= 0) return 0;
  const maximum = Math.max(
    ...cashFlow.value.months.flatMap(month => [
      Number(month.total_income_cents) || 0,
      Number(month.total_expenses_cents) || 0,
    ]),
    1,
  );
  return Math.max(numeric / maximum * 100, 2);
}

async function loadReport() {
  if (!hasValidRange.value) {
    errorMessage.value = 'Choose a valid date range.';
    return;
  }

  const requestId = ++reportRequestId;
  loading.value = true;
  errorMessage.value = '';
  try {
    if (reportMode.value === 'cashflow') {
      const result = await GetCashFlowReport(startDate.value, endDate.value);
      if (requestId !== reportRequestId) return;
      cashFlow.value = result || emptyCashFlow(startDate.value, endDate.value);
    } else if (reportMode.value === 'income') {
      const result = await GetIncomeReport(startDate.value, endDate.value);
      if (requestId !== reportRequestId) return;
      report.value = result || emptyReport(startDate.value, endDate.value);
    } else {
      const result = await GetSpendingReport(startDate.value, endDate.value);
      if (requestId !== reportRequestId) return;
      report.value = result || emptyReport(startDate.value, endDate.value);
    }
  } catch (error) {
    if (requestId !== reportRequestId) return;
    console.error('Failed to load report:', error);
    if (reportMode.value === 'cashflow') {
      cashFlow.value = emptyCashFlow(startDate.value, endDate.value);
    } else {
      report.value = emptyReport(startDate.value, endDate.value);
    }
    errorMessage.value = 'Could not load the report for this period.';
  } finally {
    if (requestId === reportRequestId) loading.value = false;
  }
}

function changeMonth(offset) {
  const reference = new Date(`${startDate.value}T00:00:00`);
  const baseDate = Number.isNaN(reference.getTime()) ? new Date() : reference;
  const range = monthRange(new Date(baseDate.getFullYear(), baseDate.getMonth() + offset, 1));
  startDate.value = range.startDate;
  endDate.value = range.endDate;
  loadReport();
}

function goToCurrentMonth() {
  const range = monthRange(new Date());
  startDate.value = range.startDate;
  endDate.value = range.endDate;
  loadReport();
}

function selectRecentMonths(count) {
  const today = new Date();
  const start = new Date(today.getFullYear(), today.getMonth() - (count - 1), 1);
  const end = new Date(today.getFullYear(), today.getMonth() + 1, 0);
  startDate.value = formatDate(start);
  endDate.value = formatDate(end);
  loadReport();
}

onMounted(loadReport);
watch(() => props.refreshKey, loadReport);
watch(reportMode, loadReport);
</script>

<style scoped>
.reports-view {
  --report-spacing: clamp(6px, 1.4vh, 16px);
  height: 100%;
  padding: var(--report-spacing);
  container: reports / size;
}

.report-dashboard {
  background: linear-gradient(180deg, rgba(245, 249, 255, 0.7) 0, #fff 260px);
  color: #212121;
}

.report-overview {
  height: 100cqh;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.report-header {
  flex: 0 0 auto;
  padding: var(--report-spacing);
  white-space: normal;
}

.overview-content {
  display: flex;
  flex-direction: column;
  flex: 1 1 0;
  min-height: 0;
  gap: var(--report-spacing);
  padding: var(--report-spacing);
}

.overview-content > :not(.report-charts) {
  flex: 0 0 auto;
}

.report-dashboard .text-medium-emphasis {
  color: rgba(33, 33, 33, 0.68) !important;
}

.period-filter {
  border: 1px solid rgba(0, 0, 0, 0.06);
  padding: 8px;
}

.period-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(130px, 0.65fr);
  max-width: 1000px;
}

.period-fields > .v-col {
  min-width: 0;
  max-width: none;
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.summary-card {
  padding: 12px;
  transition: transform 160ms ease, box-shadow 160ms ease;
}

.summary-value {
  font-size: clamp(16px, 2vw, 24px);
  line-height: 1.3;
  margin-block: 4px;
  overflow-wrap: anywhere;
}

.summary-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.08);
}

.chart-card,
.insights-card {
  background-color: rgba(255, 255, 255, 0.88);
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.report-charts {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
  flex: 1 1 0;
  min-height: 0;
  gap: var(--report-spacing);
}

.report-sidebar {
  display: grid;
  grid-template-rows: minmax(0, 1.1fr) minmax(0, 1fr);
  min-height: 0;
  min-width: 0;
  gap: var(--report-spacing);
}

.panel-heading {
  padding: 10px 12px 6px;
  flex: 0 0 auto;
  white-space: normal;
}

.panel-heading .text-h6 {
  font-size: 18px !important;
  line-height: 1.3;
}

.distribution-tabs {
  flex: 0 0 auto;
}

.distribution-content {
  padding: 12px;
  flex: 1 1 0;
  min-height: 0;
  overflow-y: auto;
}

.bar-chart {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.bar-chart-row,
.cashflow-row {
  min-width: 0;
}

.cashflow-tracks {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.bar-chart-track {
  height: 14px;
  overflow: hidden;
  background: #edf1f5;
  border-radius: 999px;
}

.cashflow-tracks .bar-chart-track {
  height: 10px;
}

.bar-chart-fill {
  height: 100%;
  min-width: 0;
  border-radius: inherit;
  box-shadow: inset 0 -1px 0 rgba(0, 0, 0, 0.12);
  transition: width 300ms ease;
}

.payment-chart-layout {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  min-height: 0;
  gap: 12px;
  container-type: size;
}

.payment-content {
  flex: 1 1 0;
  min-height: 0;
  padding: 6px 12px 12px;
}

.donut-chart {
  width: min(160px, 44cqw, 100cqh);
  aspect-ratio: 1;
  display: grid;
  place-items: center;
  flex: 0 0 auto;
  border-radius: 50%;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.08);
}

.donut-center {
  width: 68%;
  height: 68%;
  display: grid;
  place-content: center;
  text-align: center;
  background: white;
  border-radius: 50%;
}

.donut-value {
  font-size: clamp(13px, 5cqw, 24px);
}

.payment-legend {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: 13px;
}

.insight-list {
  list-style: none;
  display: grid;
  grid-template-rows: repeat(3, minmax(0, 1fr));
  flex: 1 1 0;
  min-height: 0;
  gap: 4px;
  padding: 2px 12px 10px;
}

.insight-item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.insight-item > div {
  min-width: 0;
  overflow-wrap: anywhere;
}

.insight-title {
  font-size: 14px;
  line-height: 1.25;
}

.insight-value {
  font-size: 12px;
  line-height: 1.3;
}

.report-details {
  padding: 0 var(--report-spacing) var(--report-spacing);
}

.legend-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.legend-dot {
  width: 12px;
  height: 12px;
  flex: 0 0 auto;
  border-radius: 50%;
}

.legend-dot-paid {
  background: #2e7d32;
}

.legend-dot-pending {
  background: #fb8c00;
}

.legend-dot-expense {
  background: #e53935;
}

.report-table {
  overflow-x: auto;
}

.share-value {
  min-width: 45px;
  text-align: right;
}

@container reports (max-height: 650px) {
  .overview-description,
  .panel-description,
  .summary-caption,
  .summary-icon {
    display: none;
  }

  .report-header,
  .overview-content {
    padding: 8px;
  }

  .overview-content,
  .report-charts,
  .report-sidebar {
    gap: 8px;
  }

  .summary-card {
    padding: 8px 10px;
  }

  .summary-value {
    margin-block: 2px 0;
  }

  .panel-heading {
    padding: 8px 10px 4px;
  }
}

@container reports (max-width: 900px) {
  .report-charts {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(0, 0.8fr) minmax(0, 1.2fr);
  }

  .report-sidebar {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }

  .overview-description,
  .panel-description,
  .summary-icon {
    display: none;
  }
}

@container reports (max-width: 600px) {
  .report-header {
    display: grid !important;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 4px !important;
  }

  .report-header .text-h5 {
    font-size: 16px !important;
    line-height: 1.2;
  }

  .report-header .v-btn--icon {
    width: 28px;
    height: 28px;
  }

  .report-header .v-btn:not(.v-btn--icon) {
    padding-inline: 6px;
    font-size: 10px;
  }

  .report-charts {
    grid-template-rows: minmax(90px, 0.8fr) minmax(0, 1.2fr);
  }

  .period-filter {
    padding: 4px;
  }

  .period-fields {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .period-fields > :last-child {
    grid-column: 1 / -1;
  }

  .summary-grid {
    gap: 4px;
  }

  .summary-card {
    padding: 6px;
  }

  .summary-card .text-caption {
    font-size: 10px !important;
    line-height: 1.2;
  }

  .summary-value {
    font-size: 14px;
  }

  .summary-caption {
    display: none;
  }

  .panel-heading {
    padding: 6px 8px 4px;
  }

  .panel-heading .text-h6 {
    font-size: 14px !important;
  }

  .distribution-content {
    padding: 8px;
  }

  .payment-content {
    padding: 4px 6px 6px;
  }

  .payment-chart-layout {
    flex-direction: column;
    gap: 6px;
  }

  .donut-chart {
    width: min(100px, 70cqw, calc(100cqh - 44px));
  }

  .donut-value {
    font-size: 11px;
  }

  .payment-legend {
    flex-direction: row;
    gap: 8px;
    font-size: 11px;
  }

  .legend-row {
    gap: 4px;
  }

  .legend-dot {
    width: 8px;
    height: 8px;
  }

  .insight-list {
    padding: 0 8px 6px;
    gap: 2px;
  }

  .insight-item {
    gap: 4px;
  }

  .insight-title,
  .insight-value {
    font-size: 11px;
  }
}

@container reports (min-width: 901px) and (max-height: 500px) {
  .report-charts {
    grid-template-columns: minmax(0, 1.6fr) repeat(2, minmax(0, 1fr));
  }

  .report-sidebar {
    display: contents;
  }

  .payment-chart-layout {
    flex-direction: column;
    gap: 6px;
  }

  .donut-chart {
    width: min(120px, 60cqw, calc(100cqh - 44px));
  }

  .payment-legend {
    flex-direction: row;
    gap: 12px;
  }
}
</style>
