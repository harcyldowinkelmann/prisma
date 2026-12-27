<template>
  <v-app>
    <v-main class="app-main">
      <div class="app-shell">
        <!-- PRIMARY NAVIGATION -->
        <v-tabs
          v-model="activeTab"
          bg-color="transparent"
          align-tabs="center"
          class="app-navigation"
        >
          <v-tab value="dashboard">{{ t('nav.dashboard') }}</v-tab>
          <v-tab value="metrics">{{ t('nav.metrics') }}</v-tab>
          <v-tab value="transactions">{{ t('nav.transactions') }}</v-tab>
          <v-tab value="planning">{{ t('nav.planning') }}</v-tab>
          <v-tab value="settings">{{ t('nav.settings') }}</v-tab>
        </v-tabs>

        <!-- DYNAMIC CONTENT (Changes with the selected tab) -->
        <v-window v-model="activeTab" class="app-content">
          <!-- TAB 1: DASHBOARD -->
          <v-window-item value="dashboard" class="content-window-item">
            <Metrics
              v-model:selected-month="selectedMonth"
              :currency-code="currencyCode"
              :metrics="dashboardMetrics"
              :loading="dashboardLoading"
              :error-message="dashboardError"
            />

            <v-container fluid class="pa-4 pt-0">
              <!-- Header for Dashboard with Add Column Button -->
              <div class="d-flex justify-start mb-4">
                <v-btn color="primary" prepend-icon="mdi-plus" @click="$refs.categoryModalRef.open()">
                  {{ t('dashboard.addColumn') }}
                </v-btn>
              </div>

              <!-- Horizontal Scroll Container -->
              <div
                ref="scrollContainer"
                class="d-flex overflow-x-auto flex-nowrap"
                style="gap: 16px; padding-bottom: 16px;"
                @wheel="handleScroll"
              >
                <div
                  v-for="(cat, index) in categories"
                  :key="cat.uuid"
                  draggable="true"
                  class="dashboard-column-wrapper"
                  :class="{ 'column-drop-target': dragOverColumnId === cat.uuid && draggedColumnId !== cat.uuid }"
                  style="min-width: 400px; max-width: 400px;"
                  @wheel.stop
                  @dragstart="onColumnDragStart(cat.uuid)"
                  @dragover.prevent="onColumnDragOver(cat.uuid)"
                  @drop.prevent="onColumnDrop(cat.uuid)"
                  @dragend="onColumnDragEnd"
                >
                  <Body
                    :title="cat.name"
                    :items="transactionsByCategory[cat.name] || []"
                    :currency-code="currencyCode"
                    :can-move-left="index > 0"
                    :can-move-right="index < categories.length - 1"
                    @request-add="openModal"
                    @request-edit="openEditModal"
                    @request-inactivate="inactivateTransaction"
                    @request-toggle-paid="toggleTransactionPaid"
                    @request-edit-column="$refs.categoryModalRef.open(cat)"
                    @request-archive-column="archiveColumn(cat)"
                    @request-move-left="moveColumn(index, -1)"
                    @request-move-right="moveColumn(index, 1)"
                  />
                </div>
              </div>
            </v-container>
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

      <TransactionModal
        v-model="isModalOpen"
        :category="selectedCategory"
        :currency-code="currencyCode"
        :transaction="editingTransaction"
        @saved="onTransactionSaved"
      ></TransactionModal>

      <CategoryModal ref="categoryModalRef" @saved="onColumnsChanged" />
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
import { ref, onMounted, onUnmounted, watch } from 'vue';
import { GetTransactions, GetFinancialMetrics, SoftDeleteTransaction, RestoreTransaction, SetTransactionPaid, GetCategories, GetCurrencyCode, GetLocale, SoftDeleteCategory, ReorderCategories } from '../wailsjs/go/main/App';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { getMonthRange, startOfMonth } from './utils/month';
import { setLocale, t } from './utils/i18n';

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

async function loadAllData() {
  metricsRefreshKey.value += 1;
  transactionsRefreshKey.value += 1;
  await loadDashboard();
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

// Called when modal finishes saving successfully
function onTransactionSaved() {
  console.log("Transaction saved! Time to reload data...");
  loadAllData();
}
</script>

<style>
  .app-main {
    height: 100vh;
    overflow: hidden;
  }

  .app-shell {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }

  .app-navigation {
    flex: 0 0 auto;
    border-bottom: 1px solid rgba(255, 255, 255, 0.16);
  }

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

  .reports-window-item {
    height: 100%;
  }

  .full-page-view {
    height: 100%;
  }

  .full-page-view > .v-card,
  .full-page-view > .v-row {
    width: 100%;
    min-height: 100%;
  }

  .dashboard-column-wrapper {
    border-radius: 6px;
    transition: outline-color 120ms ease;
  }

  .column-drop-target {
    outline: 2px dashed rgba(255, 255, 255, 0.85);
    outline-offset: 2px;
  }

  #logo {
    display: block;
    width: 50%;
    height: 50%;
    margin: auto;
    padding: 10% 0 0;
    background-position: center;
    background-repeat: no-repeat;
    background-size: 100% 100%;
    background-origin: content-box;
  }
</style>
