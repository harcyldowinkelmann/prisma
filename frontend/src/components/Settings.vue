<template>
  <v-container fluid class="pa-4 settings-view">
    <v-card rounded="lg" class="settings-shell">
      <v-row no-gutters class="settings-layout">
        <!-- LEFT SIDEBAR -->
        <v-col cols="12" md="3" class="settings-nav-col">
          <v-list nav density="comfortable" class="pa-3 bg-transparent">
            <v-list-item
              v-for="tab in tabs"
              :key="tab.value"
              :value="tab.value"
              :title="tab.title"
              :active="activeTab === tab.value"
              color="primary"
              rounded="lg"
              @click="activeTab = tab.value"
            ></v-list-item>
          </v-list>
        </v-col>

        <!-- RIGHT CONTENT -->
        <v-col cols="12" md="9" class="pa-4 pa-md-6">
        <v-card v-if="activeTab === 'notifications'" variant="flat">
          <v-card-title>Payment Reminders</v-card-title>
          <v-card-subtitle>
            Choose whether Prisma should notify you about due and overdue unpaid expenses.
          </v-card-subtitle>

          <v-card-text class="pt-6">
            <v-alert
              v-if="!notificationsLoading && !notificationsSupported"
              type="warning"
              variant="tonal"
              density="compact"
              class="mb-4"
            >
              Desktop payment reminders are only supported on Windows and are unavailable on this operating system.
            </v-alert>

            <v-list lines="three" class="border rounded-lg">
              <v-list-item
                prepend-icon="mdi-bell-outline"
                title="Enable payment reminders"
                :subtitle="notificationsSupported
                  ? 'The preference is saved locally and applies to the next notification check.'
                  : 'Desktop notifications are not supported on this operating system.'"
              >
                <template #append>
                  <v-switch
                    :model-value="notificationsEnabled"
                    :loading="notificationsLoading || notificationsSaving"
                    :disabled="notificationsLoading || notificationsSaving || !notificationsSupported"
                    color="primary"
                    hide-details
                    aria-label="Enable payment reminders"
                    @update:model-value="saveNotificationsEnabled"
                  ></v-switch>
                </template>
              </v-list-item>
            </v-list>

            <div class="text-caption text-medium-emphasis mt-3">
              Current status: {{ !notificationsSupported ? 'Not supported on this operating system' : (notificationsEnabled ? 'Enabled' : 'Disabled') }}
            </div>
          </v-card-text>
        </v-card>

        <v-card v-else-if="activeTab === 'currency'" variant="flat">
          <v-card-title>{{ t('settings.currency') }}</v-card-title>
          <v-card-subtitle>
            Choose the currency used to display monetary values throughout Prisma.
          </v-card-subtitle>

          <v-card-text class="pt-6">
            <v-select
              v-model="currencyCode"
              :items="currencyOptions"
              item-title="name"
              item-value="code"
              label="Display Currency"
              variant="outlined"
              :loading="currencyLoading || currencySaving"
              :disabled="currencyLoading || currencySaving"
              @update:model-value="saveCurrencyCode"
            ></v-select>

            <div class="text-caption text-medium-emphasis">
              The currency changes formatting only. It does not convert existing transaction values.
            </div>
          </v-card-text>
        </v-card>

        <v-card v-else-if="activeTab === 'language'" variant="flat">
          <v-card-title>{{ t('settings.languageTitle') }}</v-card-title>
          <v-card-subtitle>
            {{ t('settings.languageSubtitle') }}
          </v-card-subtitle>

          <v-card-text class="pt-6">
            <v-select
              v-model="localeCode"
              :items="localeOptions"
              item-title="name"
              item-value="code"
              :label="t('settings.languageLabel')"
              variant="outlined"
              :loading="localeLoading || localeSaving"
              :disabled="localeLoading || localeSaving"
              @update:model-value="saveLocale"
            ></v-select>

            <div class="text-caption text-medium-emphasis">
              {{ t('settings.languageHint') }}
            </div>
          </v-card-text>
        </v-card>

        <v-card v-else-if="activeTab === 'data'" variant="flat">
          <v-card-title>Data Management</v-card-title>
          <v-card-subtitle>
            Export transactions or protect all of your Prisma data with a portable backup.
          </v-card-subtitle>

          <v-card-text class="pt-6">
            <v-list lines="three" class="border rounded-lg">
              <v-list-item
                prepend-icon="mdi-file-delimited-outline"
                title="Export Transactions"
                subtitle="Save active and archived transactions as a CSV file for spreadsheets."
              >
                <template #append>
                  <v-btn
                    color="primary"
                    variant="tonal"
                    :loading="dataOperation === 'csv'"
                    :disabled="Boolean(dataOperation)"
                    @click="exportTransactions"
                  >
                    Export CSV
                  </v-btn>
                </template>
              </v-list-item>

              <v-divider></v-divider>

              <v-list-item
                prepend-icon="mdi-database-export-outline"
                title="Create Complete Backup"
                subtitle="Save transactions, categories, preferences, recurring schedules, and budgets in one JSON file."
              >
                <template #append>
                  <v-btn
                    color="primary"
                    variant="tonal"
                    :loading="dataOperation === 'backup'"
                    :disabled="Boolean(dataOperation)"
                    @click="createBackup"
                  >
                    Create Backup
                  </v-btn>
                </template>
              </v-list-item>

              <v-divider></v-divider>

              <v-list-item
                prepend-icon="mdi-database-import-outline"
                title="Restore Complete Backup"
                subtitle="Replace the current local data with a previously created Prisma backup."
              >
                <template #append>
                  <v-btn
                    color="error"
                    variant="tonal"
                    :loading="dataOperation === 'restore'"
                    :disabled="Boolean(dataOperation)"
                    @click="openRestoreDialog"
                  >
                    Restore Backup
                  </v-btn>
                </template>
              </v-list-item>
            </v-list>

            <v-alert
              type="info"
              variant="tonal"
              density="comfortable"
              class="mt-4"
              text="Backups are stored only in the location you choose. Keep a copy in a safe place."
            ></v-alert>
          </v-card-text>
        </v-card>

        <v-card v-else variant="flat">
          <v-card-title class="d-flex align-center pe-2">
            <v-text-field
              v-model="search"
              prepend-inner-icon="mdi-magnify"
              density="compact"
              label="Search..."
              single-line
              flat
              hide-details
              variant="outlined"
            ></v-text-field>
            <v-spacer></v-spacer>
            <v-btn
              color="primary"
              variant="tonal"
              icon="mdi-plus"
              class="ml-4"
              :aria-label="activeTab === 'categories' ? 'Add column' : 'Add item'"
              :title="activeTab === 'categories' ? 'Add column' : 'Add item'"
              @click="openModal()"
            ></v-btn>
          </v-card-title>

          <v-card-text>
            <v-table>
              <thead>
                <tr>
                  <th class="text-left">Description</th>
                  <th v-if="activeTab === 'categories'" class="text-left" style="width: 120px;">Type</th>
                  <th class="text-left" style="width: 120px;">Status</th>
                  <th class="text-right" style="width: 120px;">Actions</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in filteredItems"
                  :key="item.uuid"
                  :class="{ 'archived-item': !item.active }"
                >
                  <td>{{ item.name }}</td>
                  <td v-if="activeTab === 'categories'">
                    <v-chip :color="item.type === 1 ? 'success' : 'error'" size="small" variant="tonal">
                      {{ item.type === 1 ? 'Income' : 'Expense' }}
                    </v-chip>
                  </td>
                  <td>
                    <v-chip :color="item.active ? 'success' : 'grey'" size="small" variant="tonal">
                      {{ item.active ? 'Active' : 'Archived' }}
                    </v-chip>
                  </td>
                  <td class="text-right text-no-wrap">
                    <template v-if="item.active">
                      <v-btn
                        icon="mdi-pencil"
                        variant="text"
                        size="small"
                        color="primary"
                        :aria-label="`Edit ${item.name}`"
                        title="Edit"
                        @click="openModal(item)"
                      ></v-btn>
                      <v-btn
                        icon="mdi-archive-arrow-down-outline"
                        variant="text"
                        size="small"
                        color="error"
                        :aria-label="`Archive ${item.name}`"
                        title="Archive"
                        @click="inactivateItem(item)"
                      ></v-btn>
                    </template>
                    <v-btn
                      v-else
                      icon="mdi-archive-arrow-up-outline"
                      variant="text"
                      size="small"
                      color="success"
                      :aria-label="`Restore ${item.name}`"
                      title="Restore"
                      @click="restoreItem(item)"
                    ></v-btn>
                  </td>
                </tr>
                <tr v-if="filteredItems.length === 0">
                  <td :colspan="activeTab === 'categories' ? 4 : 3" class="text-center text-disabled py-4">No records found.</td>
                </tr>
              </tbody>
            </v-table>
          </v-card-text>
        </v-card>
        </v-col>
      </v-row>
    </v-card>

    <!-- ADD/EDIT MODAL -->
    <v-dialog v-model="isModalOpen" max-width="400px">
      <v-card>
        <v-card-title>{{ editingItem ? 'Edit Item' : 'New Item' }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model="form.name"
            label="Name"
            variant="outlined"
            autofocus
            @keyup.enter="saveItem"
          ></v-text-field>
          <v-alert
            v-if="editingItem"
            type="info"
            variant="tonal"
            density="compact"
            text="Renaming also updates existing transactions and recurring rules that use this name."
          ></v-alert>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn color="error" variant="text" @click="isModalOpen = false">Cancel</v-btn>
          <v-btn color="primary" variant="flat" @click="saveItem">Save</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="restoreDialogOpen" max-width="560px" persistent>
      <v-card>
        <v-card-title class="d-flex align-center">
          <v-icon color="error" class="me-2">mdi-alert-outline</v-icon>
          Restore Complete Backup
        </v-card-title>
        <v-card-text>
          <p class="mb-3">
            Restoring a backup replaces all current transactions, categories, preferences,
            recurring schedules, and budgets. This action cannot be undone.
          </p>
          <p class="mb-4">Create a fresh backup first if you may need the current data later.</p>
          <v-checkbox
            v-model="restoreAcknowledged"
            color="error"
            hide-details
            label="I understand that the current data will be replaced."
          ></v-checkbox>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="closeRestoreDialog">Cancel</v-btn>
          <v-btn
            color="error"
            variant="flat"
            :disabled="!restoreAcknowledged"
            :loading="dataOperation === 'restore'"
            @click="restoreBackup"
          >
            Choose Backup and Restore
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <CategoryModal ref="categoryModalRef" @saved="onCategorySaved" />

    <v-snackbar
      v-model="feedback.show"
      :color="feedback.color"
      location="top right"
      timeout="3000"
    >
      {{ feedback.message }}
      <template #actions>
        <v-btn variant="text" @click="feedback.show = false">Close</v-btn>
      </template>
    </v-snackbar>
  </v-container>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue';
import CategoryModal from './CategoryModal.vue';
import {
  ListCategories,
  SoftDeleteCategory,
  RestoreCategory,
  ListSettings,
  AddSetting,
  UpdateSetting,
  InactivateSetting,
  RestoreSetting,
  GetNotificationsEnabled,
  GetNotificationsSupported,
  SetNotificationsEnabled,
  GetCurrencyCode,
  SetCurrencyCode,
  GetLocale,
  SetLocale,
  ExportTransactionsCSV,
  CreateBackup,
  RestoreBackup
} from '../../wailsjs/go/main/App';
import { SUPPORTED_LOCALES, getLocale, setLocale, t } from '../utils/i18n';

const props = defineProps({
  categoryRefreshKey: {
    type: Number,
    default: 0,
  },
});

const emit = defineEmits(['currency-changed', 'locale-changed', 'columns-changed', 'settings-changed', 'data-restored']);

const tabs = computed(() => [
  { title: t('settings.columns'), value: 'categories' },
  { title: t('settings.subcategories'), value: 'subcategories' },
  { title: t('settings.paymentMethods'), value: 'payment_methods' },
  { title: t('settings.tags'), value: 'tags' },
  { title: t('settings.currency'), value: 'currency' },
  { title: t('settings.language'), value: 'language' },
  { title: t('settings.notifications'), value: 'notifications' },
  { title: t('settings.data'), value: 'data' },
]);

const activeTab = ref('categories');
const search = ref('');
const items = ref([]);
const isModalOpen = ref(false);
const categoryModalRef = ref(null);
const notificationsEnabled = ref(false);
const notificationsSupported = ref(true);
const notificationsLoading = ref(false);
const notificationsSaving = ref(false);
const currencyCode = ref('USD');
const currencyLoading = ref(false);
const currencySaving = ref(false);
const localeCode = ref(getLocale());
const localeLoading = ref(false);
const localeSaving = ref(false);
const localeOptions = SUPPORTED_LOCALES;
const dataOperation = ref('');
const restoreDialogOpen = ref(false);
const restoreAcknowledged = ref(false);

const currencyOptions = [
  { code: 'AUD', name: 'Australian Dollar (AUD)' },
  { code: 'BRL', name: 'Brazilian Real (BRL)' },
  { code: 'CAD', name: 'Canadian Dollar (CAD)' },
  { code: 'EUR', name: 'Euro (EUR)' },
  { code: 'GBP', name: 'British Pound (GBP)' },
  { code: 'JPY', name: 'Japanese Yen (JPY)' },
  { code: 'USD', name: 'US Dollar (USD)' },
];

const feedback = reactive({
  show: false,
  message: '',
  color: 'success'
});

const editingItem = ref(null);
const form = ref({ name: '' });

const filteredItems = computed(() => {
  if (!search.value) return items.value;
  return items.value.filter(i => i.name.toLowerCase().includes(search.value.toLowerCase()));
});

async function loadData() {
  if (activeTab.value === 'data') return;

  if (activeTab.value === 'notifications') {
    notificationsLoading.value = true;
    try {
      const [enabled, supported] = await Promise.all([
        GetNotificationsEnabled(),
        GetNotificationsSupported(),
      ]);
      notificationsEnabled.value = Boolean(enabled);
      notificationsSupported.value = Boolean(supported);
    } catch (err) {
      console.error("Error loading notification settings:", err);
      showFeedback('Could not load the notification preference.', 'error');
    } finally {
      notificationsLoading.value = false;
    }
    return;
  }

  if (activeTab.value === 'currency') {
    currencyLoading.value = true;
    try {
      currencyCode.value = await GetCurrencyCode() || 'USD';
    } catch (err) {
      console.error('Error loading currency settings:', err);
      showFeedback('Could not load the currency preference.', 'error');
    } finally {
      currencyLoading.value = false;
    }
    return;
  }

  if (activeTab.value === 'language') {
    localeLoading.value = true;
    try {
      const loaded = await GetLocale() || 'en-US';
      localeCode.value = setLocale(loaded);
    } catch (err) {
      console.error('Error loading locale settings:', err);
      showFeedback(t('settings.languageLoadError'), 'error');
    } finally {
      localeLoading.value = false;
    }
    return;
  }

  if (activeTab.value === 'categories') {
    try {
      const res = await ListCategories();
      items.value = res || [];
    } catch (err) {
      console.error('Error loading columns:', err);
      showFeedback('Could not load the columns.', 'error');
    }
    return;
  }

  try {
    const res = await ListSettings(activeTab.value);
    items.value = res || [];
  } catch (err) {
    console.error("Error loading settings:", err);
    showFeedback('Could not load the settings.', 'error');
  }
}

watch(activeTab, () => {
  search.value = '';
  isModalOpen.value = false;
  loadData();
});

watch(() => props.categoryRefreshKey, () => {
  if (activeTab.value === 'categories') loadData();
});

onMounted(() => {
  loadData();
});

function openModal(item = null) {
  if (activeTab.value === 'categories') {
    categoryModalRef.value?.open(item);
    return;
  }
  if (item) {
    editingItem.value = item;
    form.value.name = item.name;
  } else {
    editingItem.value = null;
    form.value.name = '';
  }
  isModalOpen.value = true;
}

async function onCategorySaved() {
  await loadData();
  emit('columns-changed');
  showFeedback('Column saved.', 'success');
}

function showFeedback(message, color) {
  feedback.message = message;
  feedback.color = color;
  feedback.show = true;
}

async function saveNotificationsEnabled(enabled) {
  if (notificationsSaving.value || !notificationsSupported.value) return;

  notificationsSaving.value = true;
  try {
    await SetNotificationsEnabled(Boolean(enabled));
    notificationsEnabled.value = Boolean(enabled);
    showFeedback(
      enabled ? 'Payment reminders enabled.' : 'Payment reminders disabled.',
      'success'
    );
  } catch (err) {
    console.error("Error saving notification settings:", err);
    showFeedback('Could not save the notification preference.', 'error');
  } finally {
    notificationsSaving.value = false;
  }
}

async function saveCurrencyCode(newCurrencyCode) {
  if (currencySaving.value || !newCurrencyCode) return;

  currencySaving.value = true;
  try {
    await SetCurrencyCode(newCurrencyCode);
    currencyCode.value = newCurrencyCode;
    emit('currency-changed', newCurrencyCode);
    showFeedback(`Display currency changed to ${newCurrencyCode}.`, 'success');
  } catch (err) {
    console.error('Error saving currency settings:', err);
    showFeedback('Could not save the currency preference.', 'error');
    await loadData();
  } finally {
    currencySaving.value = false;
  }
}

async function saveLocale(newLocale) {
  if (localeSaving.value || !newLocale) return;

  localeSaving.value = true;
  try {
    await SetLocale(newLocale);
    localeCode.value = setLocale(newLocale);
    emit('locale-changed', localeCode.value);
    const label = localeOptions.find(item => item.code === localeCode.value)?.name || localeCode.value;
    showFeedback(t('settings.languageSaved', { name: label }), 'success');
  } catch (err) {
    console.error('Error saving locale settings:', err);
    showFeedback(t('settings.languageSaveError'), 'error');
    await loadData();
  } finally {
    localeSaving.value = false;
  }
}

async function exportTransactions() {
  if (dataOperation.value) return;
  dataOperation.value = 'csv';
  try {
    const path = await ExportTransactionsCSV();
    if (path) showFeedback(`Transactions exported to ${path}`, 'success');
  } catch (err) {
    console.error('Error exporting transactions:', err);
    showFeedback('Could not export the transactions.', 'error');
  } finally {
    dataOperation.value = '';
  }
}

async function createBackup() {
  if (dataOperation.value) return;
  dataOperation.value = 'backup';
  try {
    const path = await CreateBackup();
    if (path) showFeedback(`Complete backup saved to ${path}`, 'success');
  } catch (err) {
    console.error('Error creating backup:', err);
    showFeedback('Could not create the backup.', 'error');
  } finally {
    dataOperation.value = '';
  }
}

function openRestoreDialog() {
  restoreAcknowledged.value = false;
  restoreDialogOpen.value = true;
}

function closeRestoreDialog() {
  if (dataOperation.value === 'restore') return;
  restoreDialogOpen.value = false;
  restoreAcknowledged.value = false;
}

async function restoreBackup() {
  if (dataOperation.value || !restoreAcknowledged.value) return;
  dataOperation.value = 'restore';
  try {
    const path = await RestoreBackup();
    if (path) {
      restoreDialogOpen.value = false;
      restoreAcknowledged.value = false;
      emit('data-restored');
      showFeedback(`Backup restored from ${path}`, 'success');
    }
  } catch (err) {
    console.error('Error restoring backup:', err);
    showFeedback(`Could not restore the backup. ${String(err)}`, 'error');
  } finally {
    dataOperation.value = '';
  }
}

async function saveItem() {
  const name = (form.value.name || '').trim();
  if (!name) {
    showFeedback('Name is required.', 'error');
    return;
  }

  try {
    if (editingItem.value) {
      await UpdateSetting(activeTab.value, editingItem.value.uuid, name);
      showFeedback('Item renamed. Existing transactions and recurring rules were updated.', 'success');
    } else {
      await AddSetting(activeTab.value, name);
      showFeedback('Item added.', 'success');
    }
    isModalOpen.value = false;
    await loadData();
    emit('settings-changed');
  } catch (err) {
    console.error("Error saving item:", err);
    showFeedback(`Could not save the item. ${String(err)}`, 'error');
  }
}

async function inactivateItem(item) {
  if (activeTab.value === 'categories') {
    if (!confirm(`Archive “${item.name}”? It will be removed from the dashboard and budget totals, and its recurring rules will stop. Transactions will remain in the history.`)) return;
    try {
      await SoftDeleteCategory(item.uuid);
      await loadData();
      emit('columns-changed');
      showFeedback('Column archived.', 'success');
    } catch (err) {
      console.error('Error archiving column:', err);
      showFeedback(`Could not archive the column. ${String(err)}`, 'error');
    }
    return;
  }

  if (!confirm("Are you sure you want to archive this item? It won't appear in the dropdowns anymore.")) return;

  try {
    await InactivateSetting(activeTab.value, item.uuid);
    await loadData();
    emit('settings-changed');
    showFeedback('Item archived.', 'success');
  } catch (err) {
    console.error("Error archiving item:", err);
    showFeedback(`Could not archive the item. ${String(err)}`, 'error');
  }
}

async function restoreItem(item) {
  if (activeTab.value === 'categories') {
    if (!confirm(`Restore “${item.name}”? It will appear on the dashboard again. Any recurring rules stopped when it was archived will remain stopped until reactivated in Planning.`)) return;
    try {
      await RestoreCategory(item.uuid);
      await loadData();
      emit('columns-changed');
      showFeedback('Column restored.', 'success');
    } catch (err) {
      console.error('Error restoring column:', err);
      showFeedback(`Could not restore the column. ${String(err)}`, 'error');
    }
    return;
  }

  if (!confirm(`Restore “${item.name}”? It will appear in the dropdowns again.`)) return;

  try {
    await RestoreSetting(activeTab.value, item.uuid);
    await loadData();
    emit('settings-changed');
    showFeedback('Item restored.', 'success');
  } catch (err) {
    console.error('Error restoring item:', err);
    showFeedback(`Could not restore the item. ${String(err)}`, 'error');
  }
}
</script>

<style scoped>
.settings-shell {
  border: 1px solid rgba(0, 77, 64, 0.14);
  box-shadow: 0 10px 26px rgba(0, 31, 26, 0.18) !important;
  overflow: hidden;
}

.settings-layout {
  min-height: 520px;
}

.settings-nav-col {
  background: #f5f9f8;
  border-right: 1px solid rgba(0, 77, 64, 0.1);
}

.archived-item {
  opacity: 0.65;
}
</style>
