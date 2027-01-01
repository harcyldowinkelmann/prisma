<template>
  <v-container fluid class="pa-4">
    <v-card rounded="lg">
      <v-card-title class="d-flex flex-wrap align-center ga-3 pa-4">
        <div>
          <div class="text-h6">{{ t('transactions.title') }}</div>
          <div class="text-caption text-medium-emphasis">
            {{ rangeSummary }}
          </div>
        </div>
        <v-spacer></v-spacer>
        <v-btn variant="tonal" prepend-icon="mdi-bank-transfer-in" @click="statementDialogOpen = true">
          {{ t('transactions.importStatement') }}
        </v-btn>
        <v-btn color="primary" prepend-icon="mdi-plus" @click="emit('request-add')">
          {{ t('transactions.newTransaction') }}
        </v-btn>
        <v-btn
          icon="mdi-refresh"
          variant="text"
          :loading="loading"
          aria-label="Refresh transactions"
          title="Refresh transactions"
          @click="loadData"
        ></v-btn>
      </v-card-title>

      <v-divider></v-divider>

      <v-card-text>
        <v-row dense>
          <v-col cols="12" md="4">
            <v-text-field
              v-model="search"
              prepend-inner-icon="mdi-magnify"
              :label="t('transactions.search')"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-text-field
              v-model="startDate"
              :label="t('common.from')"
              type="date"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-text-field
              v-model="endDate"
              :label="t('common.to')"
              type="date"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-select
              v-model="selectedCategory"
              :items="categoryOptions"
              :label="t('transactions.category')"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-select>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-select
              v-model="selectedStatus"
              :items="statusOptions"
              item-title="title"
              item-value="value"
              :label="t('transactions.status')"
              variant="outlined"
              density="compact"
              hide-details
            ></v-select>
          </v-col>
        </v-row>

        <v-row dense class="mt-2">
          <v-col cols="12" sm="6" md="2">
            <v-select
              v-model="selectedSubcategory"
              :items="subcategoryOptions"
              :label="t('transactions.subcategory')"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-select>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-select
              v-model="selectedPaymentMethod"
              :items="paymentMethodOptions"
              :label="t('transactions.paymentMethod')"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-select>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-select
              v-model="selectedTag"
              :items="tagOptions"
              :label="t('transactions.tag')"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-select>
          </v-col>
          <v-col cols="12" sm="6" md="2">
            <v-select
              v-model="selectedReconciliation"
              :items="reconciliationOptions"
              item-title="title"
              item-value="value"
              :label="t('transactions.reconciliation')"
              variant="outlined"
              density="compact"
              hide-details
            ></v-select>
          </v-col>
          <v-col cols="6" sm="4" md="2">
            <v-text-field
              v-model="minAmount"
              :prefix="currencySymbol"
              :label="t('transactions.minAmount')"
              type="number"
              min="0"
              step="0.01"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-text-field>
          </v-col>
          <v-col cols="6" sm="4" md="2">
            <v-text-field
              v-model="maxAmount"
              :prefix="currencySymbol"
              :label="t('transactions.maxAmount')"
              type="number"
              min="0"
              step="0.01"
              variant="outlined"
              density="compact"
              clearable
              hide-details
            ></v-text-field>
          </v-col>
        </v-row>

        <div class="d-flex flex-wrap align-center justify-end ga-3 mt-3">
          <div style="width: 150px;">
            <v-select
              v-model="pageSize"
              :items="pageSizeOptions"
              item-title="title"
              item-value="value"
              :label="t('transactions.perPage')"
              variant="outlined"
              density="compact"
              hide-details
            ></v-select>
          </div>
          <v-btn
            prepend-icon="mdi-filter-off"
            variant="text"
            size="small"
            :disabled="!hasActiveFilters"
            @click="clearFilters"
          >
            {{ t('transactions.clearFilters') }}
          </v-btn>
        </div>

        <v-sheet
          v-if="selectedIds.length > 0"
          color="primary"
          variant="tonal"
          rounded="lg"
          class="d-flex flex-wrap align-center ga-2 pa-2 px-3 mt-3"
        >
          <span class="text-body-2 font-weight-medium me-2">{{ selectedIds.length }} selected</span>
          <template v-if="selectedActiveIds.length > 0">
            <v-btn size="small" variant="tonal" color="success" prepend-icon="mdi-check-circle-outline" :disabled="loading" @click="bulkSetPaid(true)">
              Mark Paid
            </v-btn>
            <v-btn size="small" variant="tonal" color="warning" prepend-icon="mdi-clock-outline" :disabled="loading" @click="bulkSetPaid(false)">
              Mark Pending
            </v-btn>
            <v-btn size="small" variant="tonal" color="primary" prepend-icon="mdi-bank-check" :disabled="loading" @click="bulkSetReconciled(true)">
              Reconcile
            </v-btn>
            <v-btn size="small" variant="tonal" color="grey-darken-1" prepend-icon="mdi-bank-remove" :disabled="loading" @click="bulkSetReconciled(false)">
              Unreconcile
            </v-btn>
            <v-btn size="small" variant="tonal" color="error" prepend-icon="mdi-archive-arrow-down-outline" :disabled="loading" @click="bulkArchive">
              Archive
            </v-btn>
          </template>
          <v-btn
            v-if="selectedArchivedIds.length > 0"
            size="small"
            variant="tonal"
            color="success"
            prepend-icon="mdi-archive-arrow-up-outline"
            :disabled="loading"
            @click="bulkRestore"
          >
            Restore
          </v-btn>
          <v-spacer></v-spacer>
          <v-btn size="small" variant="text" :disabled="loading" @click="clearSelection">Clear</v-btn>
        </v-sheet>

        <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="mt-3">
          {{ errorMessage }}
        </v-alert>
        <v-alert v-if="successMessage" type="success" variant="tonal" density="compact" class="mt-3" closable @click:close="successMessage = ''">
          {{ successMessage }}
        </v-alert>
      </v-card-text>

      <v-progress-linear v-if="loading" indeterminate color="primary"></v-progress-linear>
      <v-divider></v-divider>

      <v-table fixed-header height="480px">
        <thead>
          <tr>
            <th style="width: 44px;">
              <v-checkbox-btn
                :model-value="allPageSelected"
                :indeterminate="somePageSelected"
                :disabled="transactions.length === 0"
                aria-label="Select all transactions on this page"
                @update:model-value="toggleSelectAllOnPage"
              ></v-checkbox-btn>
            </th>
            <th>Description</th>
            <th>Category</th>
            <th>Date</th>
            <th class="text-right">Amount</th>
            <th>Status</th>
            <th>Reconciliation</th>
            <th class="text-right">Actions</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="transaction in transactions"
            :key="transaction.id"
            :class="{ 'archived-transaction': !transaction.active }"
          >
            <td>
              <v-checkbox-btn
                :model-value="isSelected(transaction.id)"
                :aria-label="`Select ${transaction.description}`"
                @update:model-value="toggleSelection(transaction.id)"
              ></v-checkbox-btn>
            </td>
            <td>
              <div class="d-flex align-center ga-2">
                <span class="font-weight-medium">{{ transaction.description }}</span>
                <v-chip
                  v-if="transaction.reserve_source"
                  size="x-small"
                  color="primary"
                  variant="tonal"
                  prepend-icon="mdi-shield-check-outline"
                >
                  From Reserve
                </v-chip>
              </div>
              <div class="text-caption text-medium-emphasis transaction-details">
                {{ getTransactionDetails(transaction) }}
              </div>
            </td>
            <td>{{ transaction.category }}</td>
            <td>{{ formatDate(transaction.date) }}</td>
            <td class="text-right font-weight-medium">{{ formatMoney(transaction.amount_cents) }}</td>
            <td>
              <v-chip :color="getStatusColor(transaction)" size="small" variant="tonal">
                {{ getStatusLabel(transaction) }}
              </v-chip>
            </td>
            <td>
              <v-chip :color="transaction.reconciled ? 'primary' : 'grey'" size="small" variant="tonal">
                {{ transaction.reconciled ? 'Reconciled' : 'Unreconciled' }}
              </v-chip>
            </td>
            <td class="text-right text-no-wrap">
              <template v-if="transaction.active">
                <v-btn
                  :icon="transaction.is_paid ? 'mdi-check-circle' : 'mdi-clock-outline'"
                  variant="text"
                  size="small"
                  :color="transaction.is_paid ? 'success' : 'warning'"
                  :aria-label="transaction.is_paid ? 'Mark as pending' : 'Mark as paid'"
                  :title="transaction.is_paid ? 'Mark as pending' : 'Mark as paid'"
                  @click="togglePaid(transaction)"
                ></v-btn>
                <v-btn
                  :icon="transaction.reconciled ? 'mdi-bank-remove' : 'mdi-bank-check'"
                  variant="text"
                  size="small"
                  :color="transaction.reconciled ? 'grey' : 'primary'"
                  :aria-label="transaction.reconciled ? 'Mark as unreconciled' : 'Mark as reconciled'"
                  :title="transaction.reconciled ? 'Mark as unreconciled' : 'Mark as reconciled'"
                  @click="toggleReconciliation(transaction)"
                ></v-btn>
                <v-btn
                  icon="mdi-pencil"
                  variant="text"
                  size="small"
                  color="primary"
                  aria-label="Edit transaction"
                  title="Edit transaction"
                  @click="emit('request-edit', transaction)"
                ></v-btn>
                <v-btn
                  icon="mdi-archive-arrow-down-outline"
                  variant="text"
                  size="small"
                  color="error"
                  aria-label="Archive transaction"
                  title="Archive transaction"
                  @click="emit('request-archive', transaction.id)"
                ></v-btn>
              </template>
              <v-btn
                v-else
                icon="mdi-archive-arrow-up-outline"
                variant="text"
                size="small"
                color="success"
                aria-label="Restore transaction"
                title="Restore transaction"
                @click="emit('request-restore', transaction.id)"
              ></v-btn>
            </td>
          </tr>
          <tr v-if="!loading && transactions.length === 0">
            <td colspan="8" class="text-center text-medium-emphasis py-8">
              No transactions match the selected filters.
            </td>
          </tr>
        </tbody>
      </v-table>

      <v-divider></v-divider>
      <div class="d-flex flex-wrap align-center justify-space-between ga-2 pa-3 px-4">
        <div class="text-caption text-medium-emphasis">
          Page {{ page }} of {{ totalPages }}
        </div>
        <v-pagination
          v-model="page"
          :length="totalPages"
          :total-visible="7"
          density="compact"
          :disabled="loading || totalPages <= 1"
        ></v-pagination>
      </div>
    </v-card>

    <StatementImportDialog
      v-model="statementDialogOpen"
      :categories="categories"
      :currency-code="currencyCode"
      @imported="onStatementImported"
    />
  </v-container>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import {
  BulkRestoreTransactions,
  BulkSetTransactionsPaid,
  BulkSetTransactionsReconciled,
  BulkSoftDeleteTransactions,
  GetCategories,
  GetSettings,
  GetTransactionsPage,
  SetTransactionPaid,
  SetTransactionReconciled,
} from '../../wailsjs/go/main/App';
import { formatCurrencyFromCents, getCurrencySymbol } from '../utils/currency';
import { formatDisplayDate, t } from '../utils/i18n';
import StatementImportDialog from './StatementImportDialog.vue';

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

const emit = defineEmits(['request-add', 'request-edit', 'request-archive', 'request-restore', 'data-changed']);

const transactions = ref([]);
const totalCount = ref(0);
const page = ref(1);
const pageSize = ref(50);
const categories = ref([]);
const subcategoryOptions = ref([]);
const paymentMethodOptions = ref([]);
const tagOptions = ref([]);

const search = ref('');
const selectedCategory = ref(null);
const selectedSubcategory = ref(null);
const selectedPaymentMethod = ref(null);
const selectedTag = ref(null);
const selectedStatus = ref('all');
const selectedReconciliation = ref('all');
const startDate = ref('');
const endDate = ref('');
const minAmount = ref('');
const maxAmount = ref('');
const selectedIds = ref([]);

const loading = ref(false);
const errorMessage = ref('');
const successMessage = ref('');
const statementDialogOpen = ref(false);
let loadRequestId = 0;
let filterDebounceTimer = null;

const statusOptions = [
  { title: 'All', value: 'all' },
  { title: 'Paid', value: 'paid' },
  { title: 'Pending', value: 'pending' },
  { title: 'Archived', value: 'archived' },
];
const reconciliationOptions = [
  { title: 'All', value: 'all' },
  { title: 'Reconciled', value: 'reconciled' },
  { title: 'Unreconciled', value: 'unreconciled' },
];
const pageSizeOptions = [
  { title: '25 per page', value: 25 },
  { title: '50 per page', value: 50 },
  { title: '100 per page', value: 100 },
];

const currencySymbol = computed(() => getCurrencySymbol(props.currencyCode));
const categoryOptions = computed(() => categories.value.map(category => category.name));
const totalPages = computed(() => Math.max(1, Math.ceil(totalCount.value / pageSize.value)));

const rangeSummary = computed(() => {
  if (totalCount.value === 0) return '0 transactions';
  const start = (page.value - 1) * pageSize.value + 1;
  const end = Math.min(start + transactions.value.length - 1, totalCount.value);
  return `Showing ${start}–${end} of ${totalCount.value} transactions`;
});

const hasActiveFilters = computed(() => Boolean(
  search.value
  || selectedCategory.value
  || selectedSubcategory.value
  || selectedPaymentMethod.value
  || selectedTag.value
  || selectedStatus.value !== 'all'
  || selectedReconciliation.value !== 'all'
  || startDate.value
  || endDate.value
  || minAmount.value !== ''
  || maxAmount.value !== ''
));

const selectedTransactions = computed(() => {
  const idSet = new Set(selectedIds.value);
  return transactions.value.filter(item => idSet.has(item.id));
});
const selectedActiveIds = computed(() => selectedTransactions.value.filter(item => item.active).map(item => item.id));
const selectedArchivedIds = computed(() => selectedTransactions.value.filter(item => !item.active).map(item => item.id));
const allPageSelected = computed(() => (
  transactions.value.length > 0 && transactions.value.every(item => selectedIds.value.includes(item.id))
));
const somePageSelected = computed(() => (
  !allPageSelected.value && transactions.value.some(item => selectedIds.value.includes(item.id))
));

function parseFilterCents(rawValue) {
  const text = String(rawValue ?? '').trim();
  if (!text) return null;
  if (!/^(?:\d+|\d*\.\d{1,2})$/.test(text)) return Number.NaN;
  const [wholePart, fractionPart = ''] = text.split('.');
  const paddedFraction = fractionPart.padEnd(2, '0');
  const cents = Number((wholePart || '0') + paddedFraction);
  return Number.isSafeInteger(cents) ? cents : Number.NaN;
}

function buildFilters() {
  const filters = {
    include_archived: selectedStatus.value === 'all' || selectedStatus.value === 'archived',
    only_archived: selectedStatus.value === 'archived',
    page: page.value,
    page_size: pageSize.value,
  };
  if ((search.value || '').trim()) filters.search = search.value.trim();
  if (selectedCategory.value) filters.category = selectedCategory.value;
  if (selectedSubcategory.value) filters.subcategory = selectedSubcategory.value;
  if (selectedPaymentMethod.value) filters.payment_method = selectedPaymentMethod.value;
  if (selectedTag.value) filters.tag = selectedTag.value;
  if (startDate.value) filters.start_date = startDate.value;
  if (endDate.value) filters.end_date = endDate.value;
  if (selectedStatus.value === 'paid') filters.is_paid = true;
  if (selectedStatus.value === 'pending') filters.is_paid = false;
  if (selectedReconciliation.value === 'reconciled') filters.reconciled = true;
  if (selectedReconciliation.value === 'unreconciled') filters.reconciled = false;

  const minCents = parseFilterCents(minAmount.value);
  const maxCents = parseFilterCents(maxAmount.value);
  if (Number.isNaN(minCents) || Number.isNaN(maxCents)) {
    throw new Error('Amount filters must be valid non-negative numbers with at most two decimal places.');
  }
  if (minCents !== null && maxCents !== null && minCents > maxCents) {
    throw new Error('Minimum amount cannot exceed maximum amount.');
  }
  if (minCents !== null) filters.min_amount_cents = minCents;
  if (maxCents !== null) filters.max_amount_cents = maxCents;
  return filters;
}

async function loadFilterOptions() {
  const calls = [GetCategories()];
  const hasGetSettings = typeof GetSettings === 'function';
  if (hasGetSettings) {
    calls.push(GetSettings('subcategories'), GetSettings('payment_methods'), GetSettings('tags'));
  }
  const [categoryResults, subcategories, paymentMethods, tags] = await Promise.all(calls);
  categories.value = categoryResults || [];
  if (hasGetSettings) {
    subcategoryOptions.value = (subcategories || []).map(item => item.name);
    paymentMethodOptions.value = (paymentMethods || []).map(item => item.name);
    tagOptions.value = (tags || []).map(item => item.name);
  }
}

async function loadData() {
  const requestId = ++loadRequestId;
  loading.value = true;
  errorMessage.value = '';
  try {
    const filters = buildFilters();
    const [pageResult] = await Promise.all([
      GetTransactionsPage(filters),
      loadFilterOptions(),
    ]);
    if (requestId !== loadRequestId) return;
    transactions.value = pageResult?.items || [];
    totalCount.value = Number(pageResult?.total_count) || 0;
    if (pageResult?.page && pageResult.page !== page.value) {
      page.value = pageResult.page;
    }
    const visibleIds = new Set(transactions.value.map(item => item.id));
    selectedIds.value = selectedIds.value.filter(id => visibleIds.has(id));
  } catch (error) {
    if (requestId !== loadRequestId) return;
    console.error('Failed to load all transactions:', error);
    errorMessage.value = error?.message || 'Could not load the transaction list.';
  } finally {
    if (requestId === loadRequestId) loading.value = false;
  }
}

function scheduleFilterReload(immediate = false) {
  if (filterDebounceTimer) {
    clearTimeout(filterDebounceTimer);
    filterDebounceTimer = null;
  }
  selectedIds.value = [];
  if (page.value !== 1) {
    page.value = 1;
    return;
  }
  if (immediate) {
    return loadData();
  }
  filterDebounceTimer = setTimeout(() => {
    filterDebounceTimer = null;
    loadData();
  }, 200);
}

function clearFilters() {
  search.value = '';
  selectedCategory.value = null;
  selectedSubcategory.value = null;
  selectedPaymentMethod.value = null;
  selectedTag.value = null;
  selectedStatus.value = 'all';
  selectedReconciliation.value = 'all';
  startDate.value = '';
  endDate.value = '';
  minAmount.value = '';
  maxAmount.value = '';
  return scheduleFilterReload(true);
}

function isSelected(id) {
  return selectedIds.value.includes(id);
}

function toggleSelection(id) {
  if (isSelected(id)) {
    selectedIds.value = selectedIds.value.filter(item => item !== id);
  } else {
    selectedIds.value = [...selectedIds.value, id];
  }
}

function toggleSelectAllOnPage(checked) {
  selectedIds.value = checked ? transactions.value.map(item => item.id) : [];
}

function clearSelection() {
  selectedIds.value = [];
}

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}

function getStatusLabel(transaction) {
  if (!transaction.active) return t('column.archived');
  return transaction.is_paid ? t('column.paid') : t('column.pending');
}

function getStatusColor(transaction) {
  if (!transaction.active) return 'grey';
  return transaction.is_paid ? 'success' : 'warning';
}

function getTransactionDetails(transaction) {
  return [
    transaction.subcategory,
    transaction.payment_method,
    transaction.installments,
    transaction.tags,
  ].filter(Boolean).join(' • ');
}

async function togglePaid(transaction) {
  if (transaction.is_paid && transaction.reconciled && !confirm('This transaction is reconciled. Marking it as pending will also remove its reconciliation status. Continue?')) {
    return;
  }
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await SetTransactionPaid(transaction.id, !transaction.is_paid);
    await loadData();
    emit('data-changed');
  } catch (error) {
    console.error('Failed to update payment status:', error);
    errorMessage.value = 'Could not update the payment status.';
  }
}

async function toggleReconciliation(transaction) {
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await SetTransactionReconciled(transaction.id, !transaction.reconciled);
    await loadData();
    emit('data-changed');
  } catch (error) {
    console.error('Failed to update reconciliation state:', error);
    errorMessage.value = 'Could not update the reconciliation state.';
  }
}

async function bulkSetPaid(isPaid) {
  const ids = selectedActiveIds.value;
  if (loading.value || ids.length === 0) return;
  if (!isPaid && selectedTransactions.value.some(item => item.active && item.is_paid && item.reconciled)) {
    if (!confirm('Some selected transactions are reconciled. Marking them as pending will also remove their reconciliation status. Continue?')) {
      return;
    }
  }
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const count = await BulkSetTransactionsPaid(ids, isPaid);
    selectedIds.value = [];
    await loadData();
    emit('data-changed');
    successMessage.value = `${count} transaction${count === 1 ? '' : 's'} marked as ${isPaid ? 'paid' : 'pending'}.`;
  } catch (error) {
    console.error('Failed to bulk update payment status:', error);
    errorMessage.value = 'Could not update the selected transactions.';
  } finally {
    loading.value = false;
  }
}

async function bulkSetReconciled(reconciled) {
  const ids = selectedActiveIds.value;
  if (loading.value || ids.length === 0) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const count = await BulkSetTransactionsReconciled(ids, reconciled);
    selectedIds.value = [];
    await loadData();
    emit('data-changed');
    successMessage.value = `${count} transaction${count === 1 ? '' : 's'} marked as ${reconciled ? 'reconciled' : 'unreconciled'}.`;
  } catch (error) {
    console.error('Failed to bulk update reconciliation status:', error);
    errorMessage.value = 'Could not update reconciliation for the selected transactions.';
  } finally {
    loading.value = false;
  }
}

async function bulkArchive() {
  const ids = selectedActiveIds.value;
  if (loading.value || ids.length === 0) return;
  if (!confirm(`Archive ${ids.length} selected transaction${ids.length === 1 ? '' : 's'}? They will be removed from the totals.`)) {
    return;
  }
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const count = await BulkSoftDeleteTransactions(ids);
    selectedIds.value = [];
    await loadData();
    emit('data-changed');
    successMessage.value = `${count} transaction${count === 1 ? '' : 's'} archived.`;
  } catch (error) {
    console.error('Failed to bulk archive transactions:', error);
    errorMessage.value = 'Could not archive the selected transactions.';
  } finally {
    loading.value = false;
  }
}

async function bulkRestore() {
  const ids = selectedArchivedIds.value;
  if (loading.value || ids.length === 0) return;
  if (!confirm(`Restore ${ids.length} selected transaction${ids.length === 1 ? '' : 's'} and include them in the dashboard totals?`)) {
    return;
  }
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const count = await BulkRestoreTransactions(ids);
    selectedIds.value = [];
    await loadData();
    emit('data-changed');
    successMessage.value = `${count} transaction${count === 1 ? '' : 's'} restored.`;
  } catch (error) {
    console.error('Failed to bulk restore transactions:', error);
    errorMessage.value = 'Could not restore the selected transactions.';
  } finally {
    loading.value = false;
  }
}

async function onStatementImported(result) {
  successMessage.value = `Statement processed: ${result.imported_count} imported, ${result.reconciled_count} reconciled, ${result.skipped_count} skipped.`;
  await loadData();
  emit('data-changed');
}

onMounted(loadData);
onUnmounted(() => {
  if (filterDebounceTimer) clearTimeout(filterDebounceTimer);
});
watch(() => props.refreshKey, loadData);
watch(page, () => {
  selectedIds.value = [];
  loadData();
});
watch([selectedCategory, selectedSubcategory, selectedPaymentMethod, selectedTag, selectedStatus, selectedReconciliation, startDate, endDate, pageSize], () => {
  scheduleFilterReload(true);
});
watch([search, minAmount, maxAmount], () => {
  scheduleFilterReload(false);
});
</script>

<style scoped>
.archived-transaction {
  opacity: 0.65;
}

.transaction-details:empty {
  display: none;
}
</style>
