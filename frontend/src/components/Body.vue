<template>
  <v-card height="100%" class="prism-column d-flex flex-column" :class="columnType === 1 ? 'column-income' : 'column-expense'">
    <div class="column-accent-bar"></div>

    <v-card-title class="column-header d-flex align-center">
      <v-icon
        v-if="canMoveLeft || canMoveRight"
        icon="mdi-drag-vertical"
        size="18"
        color="grey"
        class="mr-1 column-drag-handle"
        title="Drag to reorder column"
      ></v-icon>

      <span class="column-title text-truncate" :title="title">{{ title }}</span>

      <span class="column-count-pill tabular-nums">{{ visibleItems.length }}</span>

      <v-spacer></v-spacer>

      <v-menu location="bottom end">
        <template #activator="{ props: menuProps }">
          <v-btn
            v-bind="menuProps"
            icon="mdi-filter-variant"
            variant="text"
            size="small"
            density="comfortable"
            :color="paymentFilter === 'all' ? 'grey-darken-1' : 'primary'"
            :aria-label="`Filter ${title} by payment status`"
            title="Filter by payment status"
          ></v-btn>
        </template>
        <v-list density="compact">
          <v-list-item
            v-for="option in paymentFilterOptions"
            :key="option.value"
            :title="option.title"
            :active="paymentFilter === option.value"
            @click="paymentFilter = option.value"
          ></v-list-item>
        </v-list>
      </v-menu>

      <v-menu location="bottom end">
        <template #activator="{ props: menuProps }">
          <v-btn
            v-bind="menuProps"
            icon="mdi-dots-vertical"
            variant="text"
            size="small"
            density="comfortable"
            color="grey-darken-1"
            :aria-label="`More actions for ${title} column`"
            title="Column actions"
          ></v-btn>
        </template>
        <v-list density="compact" min-width="175">
          <v-list-item
            v-if="canMoveLeft"
            prepend-icon="mdi-chevron-left"
            :title="t('column.moveLeft')"
            @click="emit('request-move-left')"
          ></v-list-item>
          <v-list-item
            v-if="canMoveRight"
            prepend-icon="mdi-chevron-right"
            :title="t('column.moveRight')"
            @click="emit('request-move-right')"
          ></v-list-item>
          <v-divider v-if="canMoveLeft || canMoveRight" class="my-1"></v-divider>
          <v-list-item
            prepend-icon="mdi-pencil-outline"
            :title="t('column.editColumn')"
            @click="emit('request-edit-column')"
          ></v-list-item>
          <v-list-item
            prepend-icon="mdi-archive-arrow-down-outline"
            :title="t('column.archiveColumn')"
            base-color="error"
            @click="emit('request-archive-column')"
          ></v-list-item>
        </v-list>
      </v-menu>

      <v-btn
        icon="mdi-plus"
        variant="tonal"
        size="x-small"
        color="primary"
        class="ms-1 column-add-btn"
        :aria-label="`Add transaction to ${title}`"
        :title="t('column.addEntry')"
        @click="onAddClick"
      ></v-btn>
    </v-card-title>

    <v-divider></v-divider>

    <v-card-text class="column-body pa-2 flex-grow-1 overflow-y-auto">
      <div v-if="!visibleItems.length" class="column-empty">
        <div class="column-empty-icon">
          <v-icon :icon="columnType === 1 ? 'mdi-cash-plus' : 'mdi-receipt-text-outline'" size="24" color="primary"></v-icon>
        </div>
        <div class="text-body-2 text-medium-emphasis mb-2">
          {{ paymentFilter === 'all' ? t('column.noTransactions') : t('column.noFilteredTransactions') }}
        </div>
        <v-btn
          v-if="paymentFilter === 'all'"
          size="small"
          variant="tonal"
          color="primary"
          prepend-icon="mdi-plus"
          class="text-none"
          @click="onAddClick"
        >
          {{ t('column.addEntry') }}
        </v-btn>
      </div>

      <v-expansion-panels v-else variant="accordion" class="custom-panels" multiple>
        <v-expansion-panel v-for="(item, index) in visibleItems" :key="item?.id || index" class="tx-panel">
          <v-expansion-panel-title class="tx-panel-title">
            <div class="d-flex align-center w-100 pe-2 ga-2">
              <v-btn
                :icon="item?.is_paid ? 'mdi-check-circle' : 'mdi-clock-outline'"
                :color="item?.is_paid ? 'success' : 'warning'"
                variant="text"
                size="x-small"
                density="compact"
                :aria-label="item?.is_paid ? `Mark ${item?.description || 'transaction'} as pending` : `Mark ${item?.description || 'transaction'} as paid`"
                :title="item?.is_paid ? 'Mark as pending' : 'Mark as paid'"
                @click.stop="onTogglePaidClick(item)"
              ></v-btn>
              <div class="flex-grow-1" style="min-width: 0;">
                <div class="d-flex justify-space-between align-center ga-2">
                  <div class="tx-description text-truncate">{{ item?.description || 'No description' }}</div>
                  <div class="tx-amount tabular-nums text-no-wrap" :class="columnType === 1 ? 'text-success' : ''">
                    {{ formatMoney(item?.amount_cents || 0) }}
                  </div>
                </div>
                <div class="tx-meta d-flex align-center flex-wrap ga-1">
                  <span>{{ formatDate(item?.date) }}</span>
                  <span v-if="item?.reserve_source" class="tx-reserve-badge text-truncate">
                    <v-icon icon="mdi-shield-check-outline" size="11" class="me-1"></v-icon>
                    {{ t('reserves.fromReserveBadge', { name: reserveNameFor(item.reserve_source) }) }}
                  </span>
                  <span v-if="transferredAmount(item) > 0" class="tx-transferred-badge text-truncate">
                    {{ t('reserves.transferredTag', { amount: formatMoney(transferredAmount(item)) }) }}
                  </span>
                  <span v-if="item?.subcategory" class="tx-meta-tag text-truncate">{{ item.subcategory }}</span>
                  <span v-if="item?.installments" class="tx-meta-tag">{{ item.installments }}</span>
                </div>
              </div>
            </div>
          </v-expansion-panel-title>

          <v-expansion-panel-text class="tx-panel-details">
            <v-row dense class="text-caption mt-1">
              <v-col cols="6" v-if="item?.subcategory"><strong>Subcategory:</strong> {{ item.subcategory }}</v-col>
              <v-col cols="6" v-if="item?.payment_method"><strong>Payment:</strong> {{ item.payment_method }}</v-col>
            </v-row>
            <v-row dense class="text-caption">
              <v-col cols="6"><strong>Status:</strong> {{ item?.is_paid ? t('column.paid') : t('column.pending') }}</v-col>
              <v-col cols="6"><strong>Date:</strong> {{ formatDate(item?.date) }}</v-col>
            </v-row>
            <v-row v-if="item?.installments || item?.tags" dense class="text-caption">
              <v-col cols="6" v-if="item?.installments"><strong>Installments:</strong> {{ item.installments }}</v-col>
              <v-col cols="6" v-if="item?.tags"><strong>Tags:</strong> {{ item.tags }}</v-col>
            </v-row>
            <v-divider class="my-2"></v-divider>
            <div class="d-flex flex-wrap justify-end ga-1">
              <v-btn
                v-if="columnType === 1 && item?.is_paid && !item?.reserve_source && remainingTransferable(item) > 0"
                size="small"
                variant="tonal"
                color="primary"
                prepend-icon="mdi-piggy-bank-outline"
                @click.stop="onTransferToReserveClick(item)"
              >
                {{ t('reserves.transferToReserve') }}
              </v-btn>
              <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-pencil-outline" @click.stop="onEditClick(item)">{{ t('common.edit') }}</v-btn>
              <v-btn size="small" variant="text" color="error" prepend-icon="mdi-archive-arrow-down-outline" @click.stop="onInactivateClick(item)">{{ t('common.archive') }}</v-btn>
            </div>
          </v-expansion-panel-text>
        </v-expansion-panel>
      </v-expansion-panels>
    </v-card-text>

    <v-divider></v-divider>

    <v-card-actions class="column-footer">
      <div>
        <div class="footer-label">{{ paymentFilter === 'all' ? t('column.total') : t('column.filteredTotal') }}</div>
        <div v-if="paymentFilter === 'all' && safeItems.length > 0" class="footer-sub">
          {{ paidCount }} {{ t('column.paid').toLowerCase() }} · {{ pendingCount }} {{ t('column.pending').toLowerCase() }}
        </div>
      </div>
      <v-spacer></v-spacer>
      <div class="footer-total tabular-nums" :class="columnType === 1 ? 'text-success' : ''">
        {{ formatMoney(totalValue) }}
      </div>
    </v-card-actions>
  </v-card>
</template>

<script setup>
import { computed, ref } from 'vue';
import { formatCurrencyFromCents } from '../utils/currency';
import { formatDisplayDate, t } from '../utils/i18n';

const props = defineProps({
  title: {
    type: String,
    required: true,
  },
  columnType: {
    type: Number,
    default: -1,
  },
  items: {
    type: Array,
    default: () => [],
  },
  currencyCode: {
    type: String,
    default: 'USD',
  },
  canMoveLeft: {
    type: Boolean,
    default: false,
  },
  canMoveRight: {
    type: Boolean,
    default: false,
  },
  reserves: {
    type: Array,
    default: () => [],
  },
  incomeTransfers: {
    type: Object,
    default: () => ({}),
  },
});

const emit = defineEmits(['request-add', 'request-edit', 'request-inactivate', 'request-toggle-paid', 'request-transfer-reserve', 'request-edit-column', 'request-archive-column', 'request-move-left', 'request-move-right']);

const safeItems = computed(() => {
  if (!props.items || !Array.isArray(props.items)) return [];
  return props.items.filter(i => i != null);
});

const paymentFilterOptions = computed(() => [
  { title: t('column.allTransactions'), value: 'all' },
  { title: t('column.paid'), value: 'paid' },
  { title: t('column.pending'), value: 'pending' },
]);
const paymentFilter = ref('all');
const visibleItems = computed(() => {
  if (paymentFilter.value === 'all') return safeItems.value;
  return safeItems.value.filter(item => Boolean(item.is_paid) === (paymentFilter.value === 'paid'));
});

const paidCount = computed(() => safeItems.value.filter(item => Boolean(item.is_paid)).length);
const pendingCount = computed(() => safeItems.value.length - paidCount.value);

function onAddClick() {
  emit('request-add', props.title)
}

function onEditClick(item) {
  if (item) emit('request-edit', item)
}

function onInactivateClick(item) {
  if (item && item.id) emit('request-inactivate', item.id)
}

function onTogglePaidClick(item) {
  if (item && item.id) emit('request-toggle-paid', item)
}

function onTransferToReserveClick(item) {
  if (item && item.id) emit('request-transfer-reserve', item)
}

function reserveNameFor(reserveUuid) {
  const found = (props.reserves || []).find(r => r.uuid === reserveUuid);
  return found?.name || 'Emergency Fund';
}

function transferredAmount(item) {
  if (!item?.id) return 0;
  return Number(props.incomeTransfers?.[item.id] || 0);
}

function remainingTransferable(item) {
  if (!item?.id) return 0;
  return Math.max(0, Number(item.amount_cents || 0) - transferredAmount(item));
}

const totalValue = computed(() => {
  return visibleItems.value.reduce((acc, item) => acc + (item.amount_cents || 0), 0)
});

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}
</script>

<style scoped>
.prism-column {
  position: relative;
  border-radius: 14px !important;
  border: 1px solid rgba(0, 77, 64, 0.14);
  box-shadow: 0 10px 26px rgba(0, 32, 26, 0.2) !important;
  overflow: hidden;
  background: #ffffff;
}

.column-accent-bar {
  height: 4px;
  width: 100%;
  flex: 0 0 auto;
}

.column-income .column-accent-bar {
  background: linear-gradient(90deg, #2e7d32 0%, #43a047 100%);
}

.column-expense .column-accent-bar {
  background: linear-gradient(90deg, #00796b 0%, #26a69a 100%);
}

.column-header {
  padding: 10px 12px 10px 14px !important;
  background: #f7faf9;
  gap: 4px;
  min-height: 52px;
}

.column-title {
  font-size: 15px;
  font-weight: 700;
  color: #1c312d;
  letter-spacing: -0.01em;
}

.column-count-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 22px;
  height: 20px;
  padding: 0 6px;
  margin-left: 6px;
  border-radius: 999px;
  background: rgba(0, 121, 107, 0.11);
  color: #00695c;
  font-size: 11px;
  font-weight: 700;
  flex: 0 0 auto;
}

.column-add-btn {
  border-radius: 8px !important;
}

.column-drag-handle {
  cursor: grab;
  opacity: 0.65;
}

.column-body {
  min-height: 180px;
  background: #f3f7f6;
  padding: 6px !important;
}

.custom-panels {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

:deep(.tx-panel) {
  background: #ffffff !important;
  border-radius: 10px !important;
  border: 1px solid rgba(0, 77, 64, 0.15);
  box-shadow: 0 2px 6px rgba(0, 45, 37, 0.08);
  overflow: hidden;
  margin-top: 0 !important;
  transition: border-color 140ms ease, box-shadow 140ms ease, transform 140ms ease;
}

:deep(.tx-panel:hover) {
  border-color: rgba(0, 121, 107, 0.34);
  box-shadow: 0 4px 12px rgba(0, 45, 37, 0.12);
}

:deep(.tx-panel.v-expansion-panel--active) {
  border-color: rgba(0, 121, 107, 0.42);
  box-shadow: 0 6px 16px rgba(0, 45, 37, 0.14);
}

:deep(.tx-panel::after) {
  display: none !important;
}

:deep(.tx-panel .v-expansion-panel__shadow) {
  box-shadow: none !important;
}

.column-empty {
  height: 100%;
  min-height: 200px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 28px 20px;
}

.column-empty-icon {
  width: 48px;
  height: 48px;
  border-radius: 14px;
  display: grid;
  place-items: center;
  background: rgba(0, 121, 107, 0.08);
  margin-bottom: 10px;
}

.tx-panel-title {
  padding: 10px 12px !important;
  min-height: 56px !important;
}

.tx-description {
  font-size: 14px;
  font-weight: 600;
  color: #1f2d2a;
}

.tx-amount {
  font-size: 13.5px;
  font-weight: 700;
  color: #263238;
}

.tx-meta {
  font-size: 11.5px;
  color: #78909c;
  margin-top: 2px;
}

.tx-meta-tag {
  background: #eef4f3;
  color: #455a64;
  padding: 1px 6px;
  border-radius: 999px;
  font-size: 10.5px;
  max-width: 110px;
}

.tx-reserve-badge {
  display: inline-flex;
  align-items: center;
  background: rgba(0, 121, 107, 0.14);
  color: #004d40;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 700;
  max-width: 160px;
}

.tx-transferred-badge {
  background: rgba(21, 101, 192, 0.11);
  color: #0d47a1;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 600;
  max-width: 140px;
}

.column-footer {
  padding: 12px 16px !important;
  background: #f4f8f7;
  min-height: 56px;
}

.footer-label {
  font-size: 12px;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: #455a64;
}

.footer-sub {
  font-size: 11px;
  color: #78909c;
}

.footer-total {
  font-size: 16px;
  font-weight: 800;
  color: #004d40;
}

:deep(.v-expansion-panel-text__wrapper) {
  padding: 4px 12px 10px !important;
}

:deep(.v-expansion-panel-title__icon) {
  align-self: flex-start;
  margin-top: 4px;
}
</style>
