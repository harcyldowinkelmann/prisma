<template>
  <v-container fluid>
    <v-sheet class="pa-4 border-sm" rounded="lg">
      <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
        <h2>{{ t('metrics.title', { period: periodTitle }) }}</h2>

        <div class="d-flex align-center ga-1">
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
            variant="text"
            size="small"
            @click="goToCurrentMonth"
          >
            {{ t('metrics.currentMonth') }}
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
      </div>

      <v-progress-linear v-if="loading" indeterminate color="primary" class="mb-3"></v-progress-linear>
      <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="mb-3">
        {{ errorMessage }}
      </v-alert>

      <v-row dense>
        <v-col
          v-for="metric in metricCards"
          :key="metric.title"
          cols="12"
          sm="6"
          md="4"
          lg="2"
        >
          <v-card
            class="pa-2 fill-height rounded-lg"
            :color="metric.color"
            variant="tonal"
          >
            <v-card-title class="text-caption pa-0 mb-1">
              {{ metric.title }}
            </v-card-title>
            <v-card-text class="text-h6 pa-0 font-weight-bold">
              {{ metric.value }}
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

    </v-sheet>
  </v-container>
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
});

const emit = defineEmits(['update:selectedMonth']);
const metrics = computed(() => ({ ...emptyMetrics(), ...props.metrics }));

const periodTitle = computed(() => formatMonthYear(props.selectedMonth));

const metricCards = computed(() => [
  {
    title: t('metrics.receivedIncome'),
    value: formatMoney(metrics.value.received_income_cents),
    color: 'success',
  },
  {
    title: t('metrics.paidExpenses'),
    value: formatMoney(metrics.value.paid_expenses_cents),
    color: 'warning',
  },
  {
    title: t('metrics.actualBalance'),
    value: formatMoney(metrics.value.actual_balance_cents),
    color: metrics.value.actual_balance_cents >= 0 ? 'success' : 'error',
  },
  {
    title: t('metrics.pendingExpenses'),
    value: formatMoney(metrics.value.pending_expenses_cents),
    color: 'warning',
  },
  {
    title: t('metrics.expectedBalance'),
    value: formatMoney(metrics.value.expected_balance_cents),
    color: metrics.value.expected_balance_cents >= 0 ? 'primary' : 'error',
  },
  {
    title: t('metrics.incomeSpent'),
    value: metrics.value.has_received_income
      ? `${Number(metrics.value.income_spent_percentage).toFixed(1)}%`
      : 'N/A',
    color: 'surface-variant',
  },
]);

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
