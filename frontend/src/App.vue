<template>
  <v-app>
    <v-main class="app-main">
      <div class="app-layout">
        <!-- LEFT SIDEBAR RAIL -->
        <aside class="app-sidebar" aria-label="Primary navigation">
          <div class="sidebar-brand">
            <div class="brand-emblem" aria-hidden="true">
              <svg viewBox="0 0 28 28" width="22" height="22" fill="none">
                <path d="M14 3L25 22H3L14 3Z" stroke="#E0F2F1" stroke-width="2" stroke-linejoin="round" />
                <path d="M14 3L14 22" stroke="#80CBC4" stroke-width="1.5" stroke-opacity="0.85" />
                <path d="M14 14L25 22" stroke="#4DB6AC" stroke-width="1.4" stroke-opacity="0.7" />
              </svg>
            </div>
            <div class="brand-text">
              <div class="brand-name">Prisma</div>
              <div class="brand-tagline">{{ t('brand.tagline') }}</div>
            </div>
          </div>

          <!-- SIDEBAR MONTHLY SNAPSHOT -->
          <div class="sidebar-snapshot">
            <div class="snapshot-header">
              <span class="snapshot-label">{{ t('sidebar.monthBalance') }}</span>
              <span class="snapshot-month">{{ periodTitle }}</span>
            </div>
            <div
              class="snapshot-balance tabular-nums"
              :class="(dashboardMetrics.actual_balance_cents || 0) >= 0 ? 'snapshot-positive' : 'snapshot-negative'"
            >
              {{ formatMoney(dashboardMetrics.actual_balance_cents || 0) }}
            </div>
            <div class="snapshot-meter">
              <div class="snapshot-meter-track">
                <div
                  class="snapshot-meter-fill"
                  :class="{ 'snapshot-meter-over': incomeSpentPercent > 100 }"
                  :style="{ width: `${Math.min(Math.max(incomeSpentPercent, 0), 100)}%` }"
                ></div>
              </div>
              <div class="snapshot-meter-caption">
                <span>{{ t('sidebar.incomeUsed') }}</span>
                <span class="tabular-nums">{{ dashboardMetrics.has_received_income ? `${incomeSpentPercent.toFixed(0)}%` : '—' }}</span>
              </div>
            </div>
          </div>

          <!-- SIDEBAR RESERVES SNAPSHOT -->
          <button
            type="button"
            class="sidebar-reserve-card"
            @click="openReservesSection"
          >
            <div class="snapshot-header">
              <span class="snapshot-label d-flex align-center ga-1">
                <v-icon icon="mdi-shield-check-outline" size="13" color="#80CBC4"></v-icon>
                {{ t('sidebar.reserves') }}
              </span>
              <span v-if="reserveOverview.runway_months > 0" class="reserve-runway-pill tabular-nums">
                {{ t('sidebar.runwayShort', { months: Number(reserveOverview.runway_months).toFixed(1) }) }}
              </span>
            </div>
            <div class="reserve-sidebar-value tabular-nums">
              {{ formatMoney(reserveOverview.total_balance_cents || 0) }}
            </div>
          </button>

          <!-- NAVIGATION ITEMS -->
          <nav class="sidebar-nav">
            <button
              v-for="item in navItems"
              :key="item.value"
              type="button"
              class="sidebar-nav-item"
              :class="{ 'is-active': activeTab === item.value }"
              @click="activeTab = item.value"
            >
              <v-icon :icon="item.icon" size="20" class="nav-icon"></v-icon>
              <span class="nav-label">{{ item.title }}</span>
            </button>
          </nav>

          <div class="sidebar-spacer"></div>

          <!-- QUICK DATA ACTIONS -->
          <div class="sidebar-footer">
            <div class="sidebar-section-label">{{ t('sidebar.quickData') }}</div>
            <button
              type="button"
              class="sidebar-action-btn"
              :disabled="Boolean(quickActionLoading)"
              @click="quickExportCsv"
            >
              <v-icon icon="mdi-file-delimited-outline" size="17"></v-icon>
              <span>{{ t('sidebar.exportCsv') }}</span>
            </button>
            <button
              type="button"
              class="sidebar-action-btn"
              :disabled="Boolean(quickActionLoading)"
              @click="quickCreateBackup"
            >
              <v-icon icon="mdi-database-export-outline" size="17"></v-icon>
              <span>{{ t('sidebar.saveBackup') }}</span>
            </button>
            <button
              type="button"
              class="sidebar-action-btn"
              @click="activeTab = 'settings'"
            >
              <v-icon icon="mdi-database-import-outline" size="17"></v-icon>
              <span>{{ t('sidebar.restoreBackup') }}</span>
            </button>
          </div>
        </aside>

        <!-- MAIN WORKSPACE -->
        <div class="app-workspace">
          <!-- STICKY TOP COMMAND BAR -->
          <header class="app-topbar">
            <div class="topbar-heading">
              <h1 class="topbar-title">{{ activeViewMeta.title }}</h1>
              <p class="topbar-subtitle">{{ activeViewMeta.subtitle }}</p>
            </div>

            <div v-if="activeTab === 'dashboard'" class="topbar-month-pill">
              <v-btn
                icon="mdi-chevron-left"
                variant="text"
                size="small"
                color="white"
                aria-label="Previous month"
                title="Previous month"
                @click="changeSelectedMonth(-1)"
              ></v-btn>
              <span class="topbar-month-label">{{ periodTitle }}</span>
              <v-btn
                icon="mdi-chevron-right"
                variant="text"
                size="small"
                color="white"
                aria-label="Next month"
                title="Next month"
                @click="changeSelectedMonth(1)"
              ></v-btn>
              <v-btn
                variant="text"
                size="x-small"
                color="white"
                class="topbar-today-btn"
                @click="goToCurrentMonth"
              >
                {{ t('metrics.currentMonth') }}
              </v-btn>
            </div>

            <div class="topbar-actions">
              <v-btn
                v-if="activeTab === 'dashboard'"
                variant="outlined"
                color="white"
                size="small"
                prepend-icon="mdi-view-column-outline"
                class="topbar-secondary-btn"
                @click="$refs.categoryModalRef.open()"
              >
                {{ t('dashboard.addColumn') }}
              </v-btn>
              <v-btn
                color="white"
                size="small"
                variant="elevated"
                prepend-icon="mdi-plus"
                class="topbar-primary-btn"
                @click="openModal('')"
              >
                {{ t('transactions.newTransaction') }}
              </v-btn>
            </div>
          </header>

          <!-- DYNAMIC CONTENT -->
          <v-window v-model="activeTab" class="app-content">
            <!-- TAB 1: DASHBOARD -->
            <v-window-item value="dashboard" class="content-window-item dashboard-window-item">
              <div class="dashboard-canvas">
                <Metrics
                  v-model:selected-month="selectedMonth"
                  :currency-code="currencyCode"
                  :metrics="dashboardMetrics"
                  :total-reserves-cents="reserveOverview.total_balance_cents || 0"
                  :loading="dashboardLoading"
                  :error-message="dashboardError"
                  hide-header
                />

                <div class="dashboard-board-section">
                  <div v-if="!dashboardLoading && categories.length === 0" class="dashboard-empty-state">
                    <v-icon icon="mdi-view-column-outline" size="42" color="white" class="mb-2" style="opacity: 0.7;"></v-icon>
                    <p class="text-body-2 mb-3">{{ t('dashboard.emptyColumns') }}</p>
                    <v-btn color="white" variant="elevated" class="topbar-primary-btn" prepend-icon="mdi-plus" @click="$refs.categoryModalRef.open()">
                      {{ t('dashboard.addColumn') }}
                    </v-btn>
                  </div>

                  <!-- Horizontal Scroll Container -->
                  <div
                    v-else
                    ref="scrollContainer"
                    class="dashboard-board"
                    @wheel="handleScroll"
                  >
                    <div
                      v-for="(cat, index) in categories"
                      :key="cat.uuid"
                      draggable="true"
                      class="dashboard-column-wrapper"
                      :class="{ 'column-drop-target': dragOverColumnId === cat.uuid && draggedColumnId !== cat.uuid }"
                      @wheel.stop
                      @dragstart="onColumnDragStart(cat.uuid)"
                      @dragover.prevent="onColumnDragOver(cat.uuid)"
                      @drop.prevent="onColumnDrop(cat.uuid)"
                      @dragend="onColumnDragEnd"
                    >
                      <Body
                        :title="cat.name"
                        :column-type="cat.type"
                        :items="transactionsByCategory[cat.name] || []"
                        :currency-code="currencyCode"
                        :can-move-left="index > 0"
                        :can-move-right="index < categories.length - 1"
                        :reserves="reserveOverview.reserves || []"
                        :income-transfers="reserveOverview.income_transfers_by_tx || {}"
                        @request-add="openModal"
                        @request-edit="openEditModal"
                        @request-inactivate="inactivateTransaction"
                        @request-toggle-paid="toggleTransactionPaid"
                        @request-transfer-reserve="openTransferReserveModal"
                        @request-edit-column="$refs.categoryModalRef.open(cat)"
                        @request-archive-column="archiveColumn(cat)"
                        @request-move-left="moveColumn(index, -1)"
                        @request-move-right="moveColumn(index, 1)"
                      />
                    </div>
                  </div>
                </div>
              </div>
            </v-window-item>

            <!-- TAB 2: METRICS & REPORTS -->
            <v-window-item value="metrics" class="content-window-item reports-window-item">
              <Reports class="full-page-view" :currency-code="currencyCode" :refresh-key="metricsRefreshKey" />
            </v-window-item>

            <!-- TAB 3: ALL TRANSACTIONS -->
            <v-window-item value="transactions" class="content-window-item">
              <Transactions
                class="full-page-view"
                :currency-code="currencyCode"
                :refresh-key="transactionsRefreshKey"
                @request-add="openModal"
                @request-edit="openEditModal"
                @request-archive="inactivateTransaction"
                @request-restore="restoreTransaction"
                @data-changed="loadAllData"
              />
            </v-window-item>

            <!-- TAB 4: PLANNING -->
            <v-window-item value="planning" class="content-window-item">
              <Planning
                :key="planningRestoreVersion"
                class="full-page-view"
                :currency-code="currencyCode"
                :refresh-key="transactionsRefreshKey"
                :category-refresh-key="categoryRefreshKey"
                :section-request="planningSectionRequest"
                @data-changed="loadAllData"
              />
            </v-window-item>

            <!-- TAB 5: SETTINGS -->
            <v-window-item value="settings" class="content-window-item">
              <Settings
                class="full-page-view"
                :category-refresh-key="categoryRefreshKey"
                @currency-changed="onCurrencyChanged"
                @columns-changed="onColumnsChanged"
                @settings-changed="onColumnsChanged"
                @data-restored="onDataRestored"
              />
            </v-window-item>
          </v-window>
        </div>
      </div>

      <TransactionModal
        v-model="isModalOpen"
        :category="selectedCategory"
        :currency-code="currencyCode"
        :transaction="editingTransaction"
        @saved="onTransactionSaved"
      ></TransactionModal>

      <CategoryModal ref="categoryModalRef" @saved="onColumnsChanged" />

      <!-- TRANSFER INCOME TO RESERVE DIALOG -->
      <v-dialog v-model="transferDialog.open" max-width="460px">
        <v-card>
          <v-card-title>{{ t('reserves.transferTitle') }}</v-card-title>
          <v-card-text>
            <div v-if="transferDialog.item" class="mb-3">
              <div class="text-subtitle-2 font-weight-bold">{{ transferDialog.item.description }}</div>
              <div class="text-caption text-medium-emphasis">
                {{ t('reserves.transferRemaining', { amount: formatMoney(transferDialogRemainingCents) }) }}
              </div>
            </div>
            <v-select
              v-model="transferDialog.reserveUuid"
              :items="reserveOverview.reserves"
              item-title="name"
              item-value="uuid"
              label="Destination Reserve"
              variant="outlined"
              class="mb-2"
            ></v-select>
            <v-text-field
              v-model="transferDialog.amount"
              :prefix="currencySymbol"
              label="Amount"
              type="number"
              min="0.01"
              step="0.01"
              variant="outlined"
              autofocus
              class="mb-2"
            ></v-text-field>
            <v-text-field
              v-model="transferDialog.note"
              :label="t('reserves.noteOptional')"
              variant="outlined"
              hide-details
            ></v-text-field>
          </v-card-text>
          <v-card-actions>
            <v-spacer></v-spacer>
            <v-btn variant="text" @click="transferDialog.open = false">{{ t('common.cancel') }}</v-btn>
            <v-btn color="primary" variant="elevated" :loading="transferDialog.saving" @click="submitTransferToReserve">
              {{ t('reserves.transferToReserve') }}
            </v-btn>
          </v-card-actions>
        </v-card>
      </v-dialog>

      <v-snackbar
        v-model="quickSnackbar.show"
        :color="quickSnackbar.color"
        location="bottom right"
        timeout="3500"
      >
        {{ quickSnackbar.text }}
        <template #actions>
          <v-btn variant="text" @click="quickSnackbar.show = false">{{ t('common.close') }}</v-btn>
        </template>
      </v-snackbar>
    </v-main>
  </v-app>
</template>

<script setup>
import Metrics from './components/Metrics.vue'
import Body from './components/Body.vue';
import TransactionModal from './components/TransactionModal.vue';
import CategoryModal from './components/CategoryModal.vue';
import Settings from './components/Settings.vue';
import Transactions from './components/Transactions.vue';
import Reports from './components/Reports.vue';
import Planning from './components/Planning.vue';
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import {
  CreateBackup,
  ExportTransactionsCSV,
  GetCategories,
  GetCurrencyCode,
  GetFinancialMetrics,
  GetLocale,
  GetReserveOverview,
  GetTransactions,
  ReorderCategories,
  RestoreTransaction,
  SetTransactionPaid,
  SoftDeleteCategory,
  SoftDeleteTransaction,
  TransferIncomeToReserve,
} from '../wailsjs/go/main/App';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { centsToDecimalString, formatCurrencyFromCents, getCurrencySymbol } from './utils/currency';
import { formatMonthYear, setLocale, t } from './utils/i18n';
import { getMonthRange, startOfMonth } from './utils/month';

const activeTab = ref('dashboard');
const isModalOpen = ref(false);
const selectedCategory = ref('');
const editingTransaction = ref(null);
const currencyCode = ref('USD');
const metricsRefreshKey = ref(0);
const transactionsRefreshKey = ref(0);
const categoryRefreshKey = ref(0);
const planningRestoreVersion = ref(0);
const selectedMonth = ref(startOfMonth(new Date()));
const dashboardMetrics = ref({});
const dashboardLoading = ref(false);
const dashboardError = ref('');
let dashboardRequestId = 0;
let unsubscribeFromRecurringGeneration;

const categories = ref([]);
const transactionsByCategory = ref({});
const scrollContainer = ref(null);
const draggedColumnId = ref(null);
const dragOverColumnId = ref(null);
const quickActionLoading = ref('');
const quickSnackbar = reactive({ show: false, text: '', color: 'success' });
const planningSectionRequest = ref(null);
const reserveOverview = ref({
  reserves: [],
  total_balance_cents: 0,
  average_monthly_expense_cents: 0,
  runway_months: 0,
  income_transfers_by_tx: {},
});
const transferDialog = reactive({
  open: false,
  item: null,
  reserveUuid: '',
  amount: '',
  note: '',
  saving: false,
});
const currencySymbol = computed(() => getCurrencySymbol(currencyCode.value));
const transferDialogRemainingCents = computed(() => {
  const item = transferDialog.item;
  if (!item?.id) return 0;
  const already = Number(reserveOverview.value.income_transfers_by_tx?.[item.id] || 0);
  return Math.max(0, Number(item.amount_cents || 0) - already);
});

function showQuickFeedback(text, color = 'success') {
  quickSnackbar.text = text;
  quickSnackbar.color = color;
  quickSnackbar.show = true;
}

function openReservesSection() {
  activeTab.value = 'planning';
  planningSectionRequest.value = { section: 'reserves', ts: Date.now() };
}

function openTransferReserveModal(item) {
  if (!item?.id) return;
  const reserves = reserveOverview.value.reserves || [];
  const defaultReserve = reserves.find(r => r.is_default) || reserves[0];
  transferDialog.item = item;
  transferDialog.reserveUuid = defaultReserve?.uuid || '';
  const balanceRemaining = Math.max(0, Number(dashboardMetrics.value.actual_balance_cents || 0));
  const itemRemaining = Math.max(0, Number(item.amount_cents || 0) - Number(reserveOverview.value.income_transfers_by_tx?.[item.id] || 0));
  const suggested = balanceRemaining > 0 ? Math.min(balanceRemaining, itemRemaining) : itemRemaining;
  transferDialog.amount = suggested > 0 ? centsToDecimalString(suggested) : '';
  transferDialog.note = '';
  transferDialog.open = true;
}

async function submitTransferToReserve() {
  if (transferDialog.saving || !transferDialog.item?.id || typeof TransferIncomeToReserve !== 'function') return;
  transferDialog.saving = true;
  try {
    const movement = await TransferIncomeToReserve(
      transferDialog.item.id,
      transferDialog.reserveUuid,
      String(transferDialog.amount ?? '').trim(),
      transferDialog.note || '',
    );
    transferDialog.open = false;
    await loadAllData();
    showQuickFeedback(
      t('reserves.transferSuccess', {
        amount: formatMoney(movement?.amount_cents || 0),
        name: movement?.reserve_name || 'Emergency Fund',
      }),
      'success',
    );
  } catch (err) {
    console.error('Failed to transfer income to reserve:', err);
    showQuickFeedback(String(err || 'Could not transfer to reserve.'), 'error');
  } finally {
    transferDialog.saving = false;
  }
}

const navItems = computed(() => [
  { value: 'dashboard', title: t('nav.dashboard'), icon: 'mdi-view-dashboard-outline' },
  { value: 'metrics', title: t('nav.metrics'), icon: 'mdi-chart-areaspline' },
  { value: 'transactions', title: t('nav.transactions'), icon: 'mdi-swap-horizontal-bold' },
  { value: 'planning', title: t('nav.planning'), icon: 'mdi-calendar-check-outline' },
  { value: 'settings', title: t('nav.settings'), icon: 'mdi-cog-outline' },
]);

const activeViewMeta = computed(() => {
  const current = navItems.value.find(item => item.value === activeTab.value) || navItems.value[0];
  return {
    title: current.title,
    subtitle: t(`nav.subtitle.${current.value}`),
  };
});

const periodTitle = computed(() => formatMonthYear(selectedMonth.value));
const incomeSpentPercent = computed(() => Number(dashboardMetrics.value.income_spent_percentage || 0));

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, currencyCode.value);
}

function changeSelectedMonth(offset) {
  selectedMonth.value = new Date(
    selectedMonth.value.getFullYear(),
    selectedMonth.value.getMonth() + offset,
    1,
  );
}

function goToCurrentMonth() {
  selectedMonth.value = startOfMonth(new Date());
}

// Horizontal scroll hijacking
function handleScroll(e) {
  if (scrollContainer.value) {
    e.preventDefault();
    scrollContainer.value.scrollLeft += e.deltaY;
  }
}

function openModal(categoryTitle) {
  editingTransaction.value = null;
  selectedCategory.value = categoryTitle || '';
  isModalOpen.value = true;
}

function openEditModal(item) {
  editingTransaction.value = item;
  selectedCategory.value = item.category;
  isModalOpen.value = true;
}

async function inactivateTransaction(uuid) {
  if (!confirm("Are you sure you want to archive this transaction? It will be removed from the totals.")) return;

  try {
    await SoftDeleteTransaction(uuid);
    await loadAllData();
  } catch (err) {
    console.error("Failed to archive transaction", err);
    alert("Error archiving transaction: " + err);
  }
}

async function toggleTransactionPaid(item) {
  if (!item?.id) return;
  if (item.is_paid && item.reconciled && !confirm('This transaction is reconciled. Marking it as pending will also remove its reconciliation status. Continue?')) {
    return;
  }

  dashboardError.value = '';
  try {
    await SetTransactionPaid(item.id, !item.is_paid);
    await loadAllData();
  } catch (err) {
    console.error('Failed to update payment status:', err);
    dashboardError.value = 'Could not update the payment status.';
  }
}

async function archiveColumn(category) {
  if (!confirm(`Archive “${category.name}”? It will be removed from the dashboard and budget totals, and its recurring rules will stop. Transactions will remain in the history.`)) return;

  try {
    await SoftDeleteCategory(category.uuid);
    await onColumnsChanged();
  } catch (err) {
    console.error('Failed to archive column:', err);
    alert('Could not archive the column.');
  }
}

async function onColumnsChanged() {
  categoryRefreshKey.value += 1;
  await loadAllData();
}

async function reorderColumns(nextCategories) {
  const previous = [...categories.value];
  categories.value = nextCategories;
  dashboardError.value = '';
  try {
    await ReorderCategories(nextCategories.map(cat => cat.uuid));
    categoryRefreshKey.value += 1;
    await loadDashboard();
  } catch (err) {
    categories.value = previous;
    console.error('Failed to reorder columns:', err);
    dashboardError.value = 'Could not save the new column order.';
  }
}

async function moveColumn(index, offset) {
  const targetIndex = index + offset;
  if (targetIndex < 0 || targetIndex >= categories.value.length) return;
  const reordered = [...categories.value];
  const [moved] = reordered.splice(index, 1);
  reordered.splice(targetIndex, 0, moved);
  await reorderColumns(reordered);
}

function onColumnDragStart(uuid) {
  draggedColumnId.value = uuid;
}

function onColumnDragOver(uuid) {
  if (draggedColumnId.value && draggedColumnId.value !== uuid) {
    dragOverColumnId.value = uuid;
  }
}

function onColumnDragEnd() {
  draggedColumnId.value = null;
  dragOverColumnId.value = null;
}

async function onColumnDrop(targetUuid) {
  const sourceUuid = draggedColumnId.value;
  onColumnDragEnd();
  if (!sourceUuid || sourceUuid === targetUuid) return;
  const sourceIndex = categories.value.findIndex(cat => cat.uuid === sourceUuid);
  const targetIndex = categories.value.findIndex(cat => cat.uuid === targetUuid);
  if (sourceIndex === -1 || targetIndex === -1) return;
  const reordered = [...categories.value];
  const [moved] = reordered.splice(sourceIndex, 1);
  reordered.splice(targetIndex, 0, moved);
  await reorderColumns(reordered);
}

async function quickExportCsv() {
  if (quickActionLoading.value || typeof ExportTransactionsCSV !== 'function') return;
  quickActionLoading.value = 'csv';
  try {
    const path = await ExportTransactionsCSV();
    if (path) {
      quickSnackbar.text = `Exported to ${path}`;
      quickSnackbar.color = 'success';
      quickSnackbar.show = true;
    }
  } catch (err) {
    console.error('Failed to export transactions:', err);
    quickSnackbar.text = 'Could not export transactions.';
    quickSnackbar.color = 'error';
    quickSnackbar.show = true;
  } finally {
    quickActionLoading.value = '';
  }
}

async function quickCreateBackup() {
  if (quickActionLoading.value || typeof CreateBackup !== 'function') return;
  quickActionLoading.value = 'backup';
  try {
    const path = await CreateBackup();
    if (path) {
      quickSnackbar.text = `Backup saved to ${path}`;
      quickSnackbar.color = 'success';
      quickSnackbar.show = true;
    }
  } catch (err) {
    console.error('Failed to create backup:', err);
    quickSnackbar.text = 'Could not create the backup.';
    quickSnackbar.color = 'error';
    quickSnackbar.show = true;
  } finally {
    quickActionLoading.value = '';
  }
}

async function loadAllData() {
  metricsRefreshKey.value += 1;
  transactionsRefreshKey.value += 1;
  await Promise.all([loadDashboard(), loadReserves()]);
}

async function loadReserves() {
  if (typeof GetReserveOverview !== 'function') return;
  try {
    const data = await GetReserveOverview();
    reserveOverview.value = {
      reserves: data?.reserves || [],
      total_balance_cents: data?.total_balance_cents || 0,
      average_monthly_expense_cents: data?.average_monthly_expense_cents || 0,
      runway_months: data?.runway_months || 0,
      income_transfers_by_tx: data?.income_transfers_by_tx || {},
    };
  } catch (err) {
    console.error('Failed to load reserve overview:', err);
  }
}

async function loadDashboard() {
  const requestId = ++dashboardRequestId;
  const { startDate, endDate } = getMonthRange(selectedMonth.value);
  dashboardLoading.value = true;
  dashboardError.value = '';
  dashboardMetrics.value = {};
  transactionsByCategory.value = {};

  try {
    const [loadedCategories, transactions, metrics] = await Promise.all([
      GetCategories(),
      GetTransactions({ start_date: startDate, end_date: endDate }),
      GetFinancialMetrics(startDate, endDate),
    ]);
    if (requestId !== dashboardRequestId) return;

    const map = Object.create(null);
    for (const transaction of transactions || []) {
      if (!Object.hasOwn(map, transaction.category)) map[transaction.category] = [];
      map[transaction.category].push(transaction);
    }
    categories.value = loadedCategories || [];
    transactionsByCategory.value = map;
    dashboardMetrics.value = metrics || {};
  } catch (err) {
    if (requestId !== dashboardRequestId) return;
    dashboardError.value = 'Could not load the dashboard for this period.';
    console.error('Failed to load dashboard:', err);
  } finally {
    if (requestId === dashboardRequestId) dashboardLoading.value = false;
  }
}

async function loadCurrency() {
  try {
    currencyCode.value = await GetCurrencyCode() || 'USD';
  } catch (err) {
    console.error('Failed to load currency settings:', err);
  }
}

async function loadLocale() {
  if (typeof GetLocale !== 'function') return;
  try {
    setLocale(await GetLocale() || 'en-US');
  } catch (err) {
    console.error('Failed to load locale settings:', err);
  }
}

async function restoreTransaction(uuid) {
  if (!confirm('Restore this transaction and include it in the dashboard totals?')) return;

  try {
    await RestoreTransaction(uuid);
    await loadAllData();
  } catch (err) {
    console.error('Failed to restore transaction', err);
    alert('Error restoring transaction: ' + err);
  }
}

function onCurrencyChanged(newCurrencyCode) {
  currencyCode.value = newCurrencyCode;
}

async function onDataRestored() {
  await loadCurrency();
  await loadLocale();
  await loadAllData();
  planningRestoreVersion.value += 1;
}

onMounted(() => {
  unsubscribeFromRecurringGeneration = EventsOn('recurring-transactions-generated', loadAllData);
  loadAllData();
  loadCurrency();
  loadLocale();
});

onUnmounted(() => unsubscribeFromRecurringGeneration?.());

watch(selectedMonth, loadDashboard, { flush: 'sync' });

function parseSavedMonth(dateText) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(dateText || '').trim());
  if (!match) return null;
  return new Date(Number(match[1]), Number(match[2]) - 1, 1);
}

// Called when modal finishes saving successfully
function onTransactionSaved(savedInfo) {
  loadAllData();
  if (!savedInfo) return;

  const savedMonthDate = parseSavedMonth(savedInfo.date);
  const savedPeriod = savedMonthDate ? formatMonthYear(savedMonthDate) : '';
  const currentMonth = selectedMonth.value;
  const isDifferentMonth = Boolean(
    savedMonthDate
    && activeTab.value === 'dashboard'
    && (savedMonthDate.getFullYear() !== currentMonth.getFullYear()
      || savedMonthDate.getMonth() !== currentMonth.getMonth())
  );

  if (savedInfo.isEditing) {
    showQuickFeedback(
      isDifferentMonth
        ? t('transaction.updatedInPeriod', { period: savedPeriod })
        : t('transaction.updated'),
      'success',
    );
    return;
  }

  if (savedInfo.installmentCount > 1) {
    showQuickFeedback(
      t('transaction.savedInstallments', {
        count: savedInfo.installmentCount,
        period: savedPeriod || formatMonthYear(currentMonth),
      }),
      'success',
    );
    return;
  }

  showQuickFeedback(
    isDifferentMonth
      ? t('transaction.savedInPeriod', { period: savedPeriod })
      : t('transaction.saved'),
    'success',
  );
}
</script>

<style>
  .app-main {
    height: 100vh;
    overflow: hidden;
    background: linear-gradient(155deg, #004d40 0%, #003e34 55%, #003128 100%);
  }

  .app-layout {
    display: flex;
    height: 100%;
    min-height: 0;
  }

  /* LEFT SIDEBAR RAIL */
  .app-sidebar {
    width: 244px;
    flex: 0 0 244px;
    display: flex;
    flex-direction: column;
    padding: 18px 14px 14px;
    background: linear-gradient(180deg, #00382f 0%, #002b24 100%);
    border-right: 1px solid rgba(224, 242, 241, 0.12);
    color: #e0f2f1;
    overflow-y: auto;
  }

  .sidebar-brand {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 4px 6px 16px;
  }

  .brand-emblem {
    width: 40px;
    height: 40px;
    border-radius: 12px;
    display: grid;
    place-items: center;
    background: linear-gradient(135deg, #00897b 0%, #004d40 100%);
    border: 1px solid rgba(178, 223, 219, 0.35);
    box-shadow: 0 6px 16px rgba(0, 0, 0, 0.24);
    flex: 0 0 auto;
  }

  .brand-name {
    font-size: 18px;
    font-weight: 700;
    letter-spacing: 0.01em;
    line-height: 1.15;
    color: #ffffff;
  }

  .brand-tagline {
    font-size: 11px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: rgba(178, 223, 219, 0.8);
    margin-top: 2px;
  }

  /* SIDEBAR SNAPSHOT WIDGET */
  .sidebar-snapshot {
    background: rgba(255, 255, 255, 0.06);
    border: 1px solid rgba(224, 242, 241, 0.14);
    border-radius: 12px;
    padding: 12px;
    margin-bottom: 16px;
  }

  .snapshot-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    margin-bottom: 4px;
  }

  .snapshot-label {
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: rgba(224, 242, 241, 0.72);
  }

  .snapshot-month {
    font-size: 11px;
    color: rgba(178, 223, 219, 0.9);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .snapshot-balance {
    font-size: 20px;
    font-weight: 700;
    line-height: 1.25;
    margin-bottom: 10px;
  }

  .sidebar-reserve-card {
    width: 100%;
    text-align: left;
    background: rgba(128, 203, 196, 0.09);
    border: 1px solid rgba(178, 223, 219, 0.22);
    border-radius: 12px;
    padding: 10px 12px;
    margin-bottom: 16px;
    color: inherit;
    cursor: pointer;
    transition: background-color 140ms ease, border-color 140ms ease;
  }

  .sidebar-reserve-card:hover {
    background: rgba(128, 203, 196, 0.16);
    border-color: rgba(178, 223, 219, 0.42);
  }

  .reserve-sidebar-value {
    font-size: 17px;
    font-weight: 700;
    color: #e0f2f1;
    margin-top: 2px;
  }

  .reserve-runway-pill {
    font-size: 10px;
    font-weight: 700;
    color: #00382f;
    background: #80cbc4;
    padding: 1px 6px;
    border-radius: 999px;
  }

  .snapshot-positive {
    color: #a7ffeb;
  }

  .snapshot-negative {
    color: #ffab91;
  }

  .snapshot-meter-track {
    height: 6px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.14);
    overflow: hidden;
    margin-bottom: 6px;
  }

  .snapshot-meter-fill {
    height: 100%;
    border-radius: inherit;
    background: linear-gradient(90deg, #4db6ac 0%, #80cbc4 100%);
    transition: width 260ms ease;
  }

  .snapshot-meter-over {
    background: linear-gradient(90deg, #ffb74d 0%, #ef5350 100%);
  }

  .snapshot-meter-caption {
    display: flex;
    justify-content: space-between;
    font-size: 11px;
    color: rgba(224, 242, 241, 0.74);
  }

  /* SIDEBAR NAV */
  .sidebar-nav {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .sidebar-nav-item {
    position: relative;
    display: flex;
    align-items: center;
    gap: 11px;
    width: 100%;
    padding: 10px 12px;
    border: 1px solid transparent;
    border-radius: 10px;
    background: transparent;
    color: rgba(224, 242, 241, 0.82);
    font-size: 14px;
    font-weight: 500;
    text-align: left;
    cursor: pointer;
    transition: background-color 160ms ease, color 160ms ease, border-color 160ms ease;
  }

  .sidebar-nav-item:hover {
    background: rgba(255, 255, 255, 0.08);
    color: #ffffff;
  }

  .sidebar-nav-item.is-active {
    background: linear-gradient(90deg, rgba(0, 137, 123, 0.42) 0%, rgba(0, 137, 123, 0.14) 100%);
    border-color: rgba(128, 203, 196, 0.35);
    color: #ffffff;
    font-weight: 600;
  }

  .sidebar-nav-item.is-active::before {
    content: "";
    position: absolute;
    left: 0;
    top: 7px;
    bottom: 7px;
    width: 3px;
    border-radius: 0 3px 3px 0;
    background: #80cbc4;
  }

  .nav-icon {
    opacity: 0.9;
  }

  .sidebar-spacer {
    flex: 1 1 auto;
  }

  /* SIDEBAR FOOTER */
  .sidebar-footer {
    margin-top: 16px;
    padding-top: 12px;
    border-top: 1px solid rgba(224, 242, 241, 0.12);
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .sidebar-section-label {
    font-size: 10px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: rgba(224, 242, 241, 0.56);
    padding: 0 6px 2px;
  }

  .sidebar-action-btn {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    padding: 8px 10px;
    border-radius: 9px;
    border: 1px solid rgba(224, 242, 241, 0.12);
    background: rgba(255, 255, 255, 0.04);
    color: rgba(224, 242, 241, 0.86);
    font-size: 12.5px;
    font-weight: 500;
    cursor: pointer;
    transition: background-color 150ms ease, border-color 150ms ease;
  }

  .sidebar-action-btn:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.11);
    border-color: rgba(178, 223, 219, 0.32);
    color: #ffffff;
  }

  .sidebar-action-btn:disabled {
    opacity: 0.5;
    cursor: default;
  }

  /* MAIN WORKSPACE */
  .app-workspace {
    flex: 1 1 auto;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .app-topbar {
    flex: 0 0 auto;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 16px;
    padding: 14px 22px;
    border-bottom: 1px solid rgba(224, 242, 241, 0.12);
    background: rgba(0, 45, 37, 0.32);
    backdrop-filter: blur(8px);
  }

  .topbar-heading {
    min-width: 0;
  }

  .topbar-title {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    line-height: 1.2;
    color: #ffffff;
  }

  .topbar-subtitle {
    margin: 2px 0 0;
    font-size: 12.5px;
    color: rgba(224, 242, 241, 0.78);
  }

  .topbar-month-pill {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 3px 6px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.09);
    border: 1px solid rgba(224, 242, 241, 0.18);
  }

  .topbar-month-label {
    min-width: 132px;
    text-align: center;
    font-size: 13.5px;
    font-weight: 600;
    color: #ffffff;
    padding: 0 6px;
  }

  .topbar-today-btn {
    border-left: 1px solid rgba(224, 242, 241, 0.2);
    border-radius: 0 999px 999px 0 !important;
    margin-left: 2px;
    padding-inline: 10px !important;
    opacity: 0.9;
  }

  .topbar-actions {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .topbar-secondary-btn {
    border-color: rgba(224, 242, 241, 0.38) !important;
    text-transform: none !important;
    letter-spacing: 0 !important;
    font-weight: 600 !important;
  }

  .topbar-primary-btn {
    color: #004d40 !important;
    text-transform: none !important;
    letter-spacing: 0 !important;
    font-weight: 700 !important;
    box-shadow: 0 4px 14px rgba(0, 0, 0, 0.2) !important;
  }

  /* CONTENT AREA */
  .app-content {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
  }

  .app-content > .v-window__container {
    height: 100%;
  }

  .content-window-item {
    min-height: 100%;
  }

  .dashboard-window-item,
  .reports-window-item {
    height: 100%;
  }

  .dashboard-canvas {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    padding: 18px 22px 20px;
    gap: 18px;
  }

  .dashboard-board-section {
    flex: 1 1 auto;
    min-height: 320px;
    display: flex;
    flex-direction: column;
  }

  .dashboard-board {
    display: flex;
    flex-wrap: nowrap;
    gap: 16px;
    height: 100%;
    min-height: 0;
    overflow-x: auto;
    padding-bottom: 6px;
  }

  .dashboard-column-wrapper {
    flex: 1 1 340px;
    min-width: 340px;
    max-width: 480px;
    height: 100%;
    border-radius: 14px;
    transition: outline-color 120ms ease, transform 150ms ease;
  }

  .dashboard-empty-state {
    flex: 1 1 auto;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    color: rgba(224, 242, 241, 0.88);
    border: 1px dashed rgba(224, 242, 241, 0.25);
    border-radius: 16px;
    padding: 36px;
    background: rgba(255, 255, 255, 0.04);
  }

  .column-drop-target {
    outline: 2px dashed rgba(178, 223, 219, 0.9);
    outline-offset: 2px;
  }

  .full-page-view {
    height: 100%;
  }

  .full-page-view > .v-card,
  .full-page-view > .v-row {
    width: 100%;
    min-height: 100%;
  }

  @media (max-width: 960px) {
    .app-sidebar {
      width: 72px;
      flex: 0 0 72px;
      padding: 14px 8px;
      align-items: center;
    }

    .brand-text,
    .sidebar-snapshot,
    .sidebar-reserve-card,
    .nav-label,
    .sidebar-section-label,
    .sidebar-action-btn span {
      display: none;
    }

    .sidebar-nav,
    .sidebar-footer {
      width: 100%;
      align-items: center;
    }

    .sidebar-nav-item,
    .sidebar-action-btn {
      justify-content: center;
      padding: 10px;
    }

    .app-topbar {
      padding: 12px 14px;
    }

    .dashboard-canvas {
      padding: 12px 14px 16px;
    }
  }
</style>
