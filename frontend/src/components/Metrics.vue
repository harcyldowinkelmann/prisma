<template>
  <section class="metrics-strip" :class="{ 'metrics-standalone': !hideHeader }">
    <div v-if="!hideHeader" class="metrics-header d-flex flex-wrap align-center justify-space-between ga-3 mb-3">
      <h2 class="text-h6 font-weight-bold text-white">{{ t('metrics.title', { period: periodTitle }) }}</h2>

      <div class="d-flex align-center ga-1">
        <v-btn
          icon="mdi-chevron-left"
          variant="text"
          size="small"
          color="white"
          aria-label="Previous month"
          title="Previous month"
          @click="changeMonth(-1)"
        ></v-btn>
        <v-btn
          prepend-icon="mdi-calendar-today"
          variant="tonal"
          size="small"
          color="white"
          @click="goToCurrentMonth"
        >
          {{ t('metrics.currentMonth') }}
        </v-btn>
        <v-btn
          icon="mdi-chevron-right"
          variant="text"
          size="small"
          color="white"
          aria-label="Next month"
          title="Next month"
          @click="changeMonth(1)"
        ></v-btn>
      </div>
    </div>

    <v-progress-linear v-if="loading" indeterminate color="teal-lighten-3" rounded class="mb-3"></v-progress-linear>
    <v-alert v-if="errorMessage" type="error" variant="elevated" density="compact" class="mb-3">
      {{ errorMessage }}
    </v-alert>

    <div class="kpi-grid">
      <article
        v-for="metric in metricCards"
        :key="metric.key"
        class="kpi-card"
        :style="{ '--kpi-accent': metric.accent, '--kpi-soft': metric.softBg }"
      >
        <div class="kpi-top">
          <span class="kpi-label">{{ metric.title }}</span>
          <span class="kpi-icon-badge" aria-hidden="true">
            <v-icon :icon="metric.icon" size="17" :color="metric.accent"></v-icon>
          </span>
        </div>
        <div class="kpi-value tabular-nums" :style="{ color: metric.valueColor }">
          {{ metric.value }}
        </div>
        <div class="kpi-hint">{{ metric.hint }}</div>
      </article>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue';
import { formatCurrencyFromCents } from '../utils/currency';
import { formatMonthYear, t } from '../utils/i18n';
import { startOfMonth } from '../utils/month';

const props = defineProps({
  currencyCode: {
    type: String,
    default: 'USD',
  },
  selectedMonth: {
    type: Date,
    required: true,
  },
  metrics: {
    type: Object,
    default: () => ({}),
  },
  loading: {
    type: Boolean,
    default: false,
  },
  errorMessage: {
    type: String,
    default: '',
  },
  hideHeader: {
    type: Boolean,
    default: false,
  },
  totalReservesCents: {
    type: Number,
    default: 0,
  },
});

const emit = defineEmits(['update:selectedMonth']);
const metrics = computed(() => ({ ...emptyMetrics(), ...props.metrics }));

const periodTitle = computed(() => formatMonthYear(props.selectedMonth));

const metricCards = computed(() => {
  const actualPositive = metrics.value.actual_balance_cents >= 0;
  const expectedPositive = metrics.value.expected_balance_cents >= 0;
  const spentHigh = metrics.value.has_received_income && Number(metrics.value.income_spent_percentage) > 100;

  return [
    {
      key: 'received-income',
      title: t('metrics.receivedIncome'),
      value: formatMoney(metrics.value.received_income_cents),
      hint: t('metrics.receivedIncomeHint'),
      icon: 'mdi-arrow-down-circle-outline',
      accent: '#2E7D32',
      softBg: 'rgba(46, 125, 50, 0.1)',
      valueColor: '#1B5E20',
    },
    {
      key: 'paid-expenses',
      title: t('metrics.paidExpenses'),
      value: formatMoney(metrics.value.paid_expenses_cents),
      hint: t('metrics.paidExpensesHint'),
      icon: 'mdi-arrow-up-circle-outline',
      accent: '#EF6C00',
      softBg: 'rgba(239, 108, 0, 0.1)',
      valueColor: '#E65100',
    },
    {
      key: 'actual-balance',
      title: t('metrics.actualBalance'),
      value: formatMoney(metrics.value.actual_balance_cents),
      hint: Number(metrics.value.reserve_allocated_cents || 0) > 0
        ? t('metrics.actualBalanceAfterReserve', { amount: formatMoney(metrics.value.reserve_allocated_cents) })
        : t('metrics.actualBalanceHint'),
      icon: 'mdi-wallet-outline',
      accent: actualPositive ? '#00796B' : '#C62828',
      softBg: actualPositive ? 'rgba(0, 121, 107, 0.11)' : 'rgba(198, 40, 40, 0.1)',
      valueColor: actualPositive ? '#004D40' : '#B71C1C',
    },
    {
      key: 'pending-expenses',
      title: t('metrics.pendingExpenses'),
      value: formatMoney(metrics.value.pending_expenses_cents),
      hint: t('metrics.pendingExpensesHint'),
      icon: 'mdi-clock-outline',
      accent: '#F57C00',
      softBg: 'rgba(245, 124, 0, 0.11)',
      valueColor: '#E65100',
    },
    {
      key: 'expected-balance',
      title: t('metrics.expectedBalance'),
      value: formatMoney(metrics.value.expected_balance_cents),
      hint: !expectedPositive && props.totalReservesCents >= Math.abs(metrics.value.expected_balance_cents)
        ? t('metrics.expectedCoveredByReserve')
        : t('metrics.expectedBalanceHint'),
      icon: 'mdi-scale-balance',
      accent: expectedPositive ? '#1565C0' : '#C62828',
      softBg: expectedPositive ? 'rgba(21, 101, 192, 0.1)' : 'rgba(198, 40, 40, 0.1)',
      valueColor: expectedPositive ? '#0D47A1' : '#B71C1C',
    },
    {
      key: 'income-spent',
      title: t('metrics.incomeSpent'),
      value: metrics.value.has_received_income
        ? `${Number(metrics.value.income_spent_percentage).toFixed(1)}%`
        : 'N/A',
      hint: t('metrics.incomeSpentHint'),
      icon: 'mdi-chart-donut',
      accent: spentHigh ? '#C62828' : '#00695C',
      softBg: spentHigh ? 'rgba(198, 40, 40, 0.1)' : 'rgba(0, 105, 92, 0.1)',
      valueColor: spentHigh ? '#B71C1C' : '#263238',
    },
  ];
});

function emptyMetrics() {
  return {
    received_income_cents: 0,
    paid_expenses_cents: 0,
    pending_expenses_cents: 0,
    actual_balance_cents: 0,
    expected_balance_cents: 0,
    income_spent_percentage: 0,
    has_received_income: false,
    categories: [],
  };
}

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function changeMonth(offset) {
  emit('update:selectedMonth', new Date(
    props.selectedMonth.getFullYear(),
    props.selectedMonth.getMonth() + offset,
    1,
  ));
}

function goToCurrentMonth() {
  emit('update:selectedMonth', startOfMonth(new Date()));
}
</script>

<style scoped>
.metrics-strip {
  flex: 0 0 auto;
}

.metrics-standalone {
  padding: 16px 20px 0;
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 12px;
}

.kpi-card {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  padding: 13px 15px 12px;
  border-radius: 13px;
  background: #ffffff;
  border: 1px solid rgba(0, 77, 64, 0.12);
  box-shadow: 0 8px 22px rgba(0, 32, 26, 0.16);
  overflow: hidden;
  transition: transform 160ms ease, box-shadow 160ms ease;
}

.kpi-card::before {
  content: "";
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 3.5px;
  background: var(--kpi-accent);
}

.kpi-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 26px rgba(0, 32, 26, 0.24);
}

.kpi-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}

.kpi-label {
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: #546e7a;
  line-height: 1.2;
}

.kpi-icon-badge {
  width: 28px;
  height: 28px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  background: var(--kpi-soft);
  flex: 0 0 auto;
}

.kpi-value {
  font-size: clamp(18px, 1.55vw, 23px);
  font-weight: 800;
  line-height: 1.2;
  letter-spacing: -0.01em;
  overflow-wrap: anywhere;
}

.kpi-hint {
  margin-top: 5px;
  font-size: 11.5px;
  color: #78909c;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (max-width: 1320px) {
  .kpi-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
