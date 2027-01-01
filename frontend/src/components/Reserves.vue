<template>
  <v-card-text class="pa-4">
    <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="mb-4" closable @click:close="errorMessage = ''">
      {{ errorMessage }}
    </v-alert>
    <v-alert v-if="successMessage" type="success" variant="tonal" density="compact" class="mb-4" closable @click:close="successMessage = ''">
      {{ successMessage }}
    </v-alert>
    <v-progress-linear v-if="loading" indeterminate color="primary" class="mb-3"></v-progress-linear>

    <!-- SUMMARY HEADER -->
    <div class="d-flex flex-wrap align-center ga-2 mb-4">
      <div>
        <div class="text-h6 font-weight-bold">{{ t('reserves.title') }}</div>
        <div class="text-caption text-medium-emphasis">
          {{ t('reserves.subtitle') }}
        </div>
      </div>
      <v-spacer></v-spacer>
      <v-btn
        color="primary"
        prepend-icon="mdi-plus"
        :disabled="loading"
        @click="openCreateDialog"
      >
        {{ t('reserves.newReserve') }}
      </v-btn>
    </div>

    <v-row dense class="mb-4">
      <v-col cols="12" sm="4">
        <v-card color="primary" variant="tonal" class="pa-3 fill-height">
          <div class="text-caption">{{ t('reserves.totalBalance') }}</div>
          <div class="text-h5 font-weight-bold tabular-nums">{{ formatMoney(overview.total_balance_cents) }}</div>
        </v-card>
      </v-col>
      <v-col cols="12" sm="4">
        <v-card color="success" variant="tonal" class="pa-3 fill-height">
          <div class="text-caption">{{ t('reserves.runway') }}</div>
          <div class="text-h5 font-weight-bold tabular-nums">
            {{ runwayLabel }}
          </div>
          <div class="text-caption text-medium-emphasis">
            {{ overview.average_monthly_expense_cents > 0
              ? t('reserves.runwayHint', { avg: formatMoney(overview.average_monthly_expense_cents) })
              : t('reserves.runwayNoExpenses') }}
          </div>
        </v-card>
      </v-col>
      <v-col cols="12" sm="4">
        <v-card variant="outlined" class="pa-3 fill-height d-flex flex-column justify-space-between">
          <div class="d-flex align-center justify-space-between ga-2">
            <div>
              <div class="text-subtitle-2 font-weight-bold">{{ t('reserves.autoSweepTitle') }}</div>
              <div class="text-caption text-medium-emphasis">
                {{ t('reserves.autoSweepHint', { month: overview.auto_sweep_from_month || '—' }) }}
              </div>
            </div>
            <v-switch
              :model-value="overview.auto_sweep_enabled"
              color="primary"
              hide-details
              density="compact"
              :disabled="loading"
              aria-label="Enable automatic month-close transfer"
              @update:model-value="toggleAutoSweep"
            ></v-switch>
          </div>
        </v-card>
      </v-col>
    </v-row>

    <!-- RESERVE CARDS -->
    <v-row dense class="mb-6">
      <v-col v-for="reserve in overview.reserves" :key="reserve.uuid" cols="12" md="6">
        <v-card variant="outlined" rounded="lg" class="reserve-card pa-4 fill-height d-flex flex-column">
          <div class="d-flex align-center justify-space-between ga-2 mb-2">
            <div class="d-flex align-center ga-2">
              <v-icon :icon="reserve.is_default ? 'mdi-shield-check-outline' : 'mdi-piggy-bank-outline'" color="primary"></v-icon>
              <span class="text-subtitle-1 font-weight-bold">{{ reserve.name }}</span>
              <v-chip v-if="reserve.is_default" size="x-small" color="primary" variant="tonal">
                {{ t('reserves.defaultBadge') }}
              </v-chip>
            </div>
            <div class="d-flex align-center">
              <v-btn
                icon="mdi-pencil-outline"
                size="x-small"
                variant="text"
                color="primary"
                :title="t('common.edit')"
                @click="openEditDialog(reserve)"
              ></v-btn>
              <v-btn
                v-if="!reserve.is_default"
                icon="mdi-archive-arrow-down-outline"
                size="x-small"
                variant="text"
                color="error"
                :title="t('common.archive')"
                @click="archiveReserve(reserve)"
              ></v-btn>
            </div>
          </div>

          <div class="text-h4 font-weight-bold text-primary tabular-nums mb-2">
            {{ formatMoney(reserve.balance_cents) }}
          </div>

          <div v-if="reserve.target_cents > 0" class="mb-3">
            <div class="d-flex justify-space-between text-caption text-medium-emphasis mb-1">
              <span>{{ t('reserves.targetProgress', { target: formatMoney(reserve.target_cents) }) }}</span>
              <span class="font-weight-bold">{{ targetPercent(reserve) }}%</span>
            </div>
            <v-progress-linear
              :model-value="Math.min(targetPercent(reserve), 100)"
              color="primary"
              height="7"
              rounded
            ></v-progress-linear>
          </div>
          <div v-else class="text-caption text-medium-emphasis mb-3">
            {{ t('reserves.noTarget') }}
          </div>

          <v-spacer></v-spacer>
          <div class="d-flex flex-wrap ga-2 pt-2">
            <v-btn
              size="small"
              color="primary"
              variant="tonal"
              prepend-icon="mdi-tune-variant"
              :disabled="loading"
              @click="openAdjustDialog(reserve)"
            >
              {{ t('reserves.adjustBalance') }}
            </v-btn>
            <v-btn
              size="small"
              color="warning"
              variant="tonal"
              prepend-icon="mdi-cash-fast"
              :disabled="loading || reserve.balance_cents <= 0"
              @click="openWithdrawDialog(reserve)"
            >
              {{ t('reserves.withdraw') }}
            </v-btn>
          </div>
        </v-card>
      </v-col>
    </v-row>

    <!-- MOVEMENT HISTORY -->
    <div class="text-subtitle-1 font-weight-bold mb-2">{{ t('reserves.historyTitle') }}</div>
    <v-table density="comfortable" class="border rounded-lg">
      <thead>
        <tr>
          <th>Date</th>
          <th>Reserve</th>
          <th>Type</th>
          <th>Note</th>
          <th class="text-right">Amount</th>
          <th class="text-right">Balance After</th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="overview.movements.length === 0">
          <td colspan="6" class="text-center text-medium-emphasis py-6">
            {{ t('reserves.historyEmpty') }}
          </td>
        </tr>
        <tr v-for="movement in overview.movements" :key="movement.uuid">
          <td class="text-no-wrap">{{ formatDate(movement.date) }}</td>
          <td class="font-weight-medium">{{ movement.reserve_name || 'Emergency Fund' }}</td>
          <td>
            <v-chip :color="movementColor(movement.type, movement.amount_cents)" size="x-small" variant="tonal">
              {{ movementLabel(movement.type) }}
            </v-chip>
          </td>
          <td class="text-caption">{{ movement.note || '—' }}</td>
          <td
            class="text-right font-weight-bold tabular-nums text-no-wrap"
            :class="movement.amount_cents >= 0 ? 'text-success' : 'text-error'"
          >
            {{ movement.amount_cents >= 0 ? '+' : '' }}{{ formatMoney(movement.amount_cents) }}
          </td>
          <td class="text-right tabular-nums text-no-wrap">{{ formatMoney(movement.balance_after_cents) }}</td>
        </tr>
      </tbody>
    </v-table>

    <!-- ADJUST BALANCE DIALOG -->
    <v-dialog v-model="adjustDialog.open" max-width="440px">
      <v-card>
        <v-card-title>{{ t('reserves.adjustDialogTitle', { name: adjustDialog.reserve?.name || '' }) }}</v-card-title>
        <v-card-text>
          <div class="text-caption text-medium-emphasis mb-3">
            {{ t('reserves.currentBalanceLabel', { amount: formatMoney(adjustDialog.reserve?.balance_cents || 0) }) }}
          </div>
          <v-text-field
            v-model="adjustDialog.balance"
            :prefix="currencySymbol"
            :label="t('reserves.newBalanceLabel')"
            type="number"
            min="0"
            step="0.01"
            variant="outlined"
            autofocus
            class="mb-2"
          ></v-text-field>
          <v-text-field
            v-model="adjustDialog.note"
            :label="t('reserves.noteOptional')"
            placeholder="e.g., Initial balance, Monthly yield"
            variant="outlined"
            hide-details
          ></v-text-field>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="adjustDialog.open = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="elevated" :loading="loading" @click="submitAdjustBalance">{{ t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- WITHDRAW DIALOG -->
    <v-dialog v-model="withdrawDialog.open" max-width="480px">
      <v-card>
        <v-card-title>{{ t('reserves.withdrawDialogTitle', { name: withdrawDialog.reserve?.name || '' }) }}</v-card-title>
        <v-card-text>
          <div class="text-caption text-medium-emphasis mb-3">
            {{ t('reserves.availableLabel', { amount: formatMoney(withdrawDialog.reserve?.balance_cents || 0) }) }}
          </div>
          <v-row dense>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model="withdrawDialog.amount"
                :prefix="currencySymbol"
                :label="t('reserves.withdrawAmountLabel')"
                type="number"
                min="0.01"
                step="0.01"
                variant="outlined"
                autofocus
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model="withdrawDialog.date"
                label="Date"
                type="date"
                variant="outlined"
              ></v-text-field>
            </v-col>
            <v-col cols="12">
              <v-select
                v-model="withdrawDialog.category"
                :items="incomeCategoryNames"
                :label="t('reserves.destinationColumn')"
                variant="outlined"
              ></v-select>
            </v-col>
            <v-col cols="12">
              <v-text-field
                v-model="withdrawDialog.description"
                label="Description"
                variant="outlined"
              ></v-text-field>
            </v-col>
            <v-col cols="12">
              <v-text-field
                v-model="withdrawDialog.note"
                :label="t('reserves.noteOptional')"
                variant="outlined"
                hide-details
              ></v-text-field>
            </v-col>
          </v-row>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="withdrawDialog.open = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="warning" variant="elevated" :loading="loading" @click="submitWithdraw">{{ t('reserves.withdraw') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- CREATE / EDIT RESERVE DIALOG -->
    <v-dialog v-model="reserveDialog.open" max-width="440px">
      <v-card>
        <v-card-title>{{ reserveDialog.editingUuid ? t('reserves.editReserve') : t('reserves.newReserve') }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model="reserveDialog.name"
            label="Name"
            placeholder="e.g., Motorcycle Maintenance, Travel"
            variant="outlined"
            autofocus
            class="mb-2"
          ></v-text-field>
          <v-text-field
            v-if="!reserveDialog.editingUuid"
            v-model="reserveDialog.initialBalance"
            :prefix="currencySymbol"
            :label="t('reserves.initialBalanceLabel')"
            type="number"
            min="0"
            step="0.01"
            variant="outlined"
            class="mb-2"
          ></v-text-field>
          <v-text-field
            v-model="reserveDialog.target"
            :prefix="currencySymbol"
            :label="t('reserves.targetOptional')"
            type="number"
            min="0"
            step="0.01"
            variant="outlined"
            hide-details
          ></v-text-field>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="reserveDialog.open = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="elevated" :loading="loading" @click="submitReserveForm">{{ t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-card-text>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';
import {
  AdjustReserveBalance,
  ArchiveReserve,
  CreateReserve,
  GetReserveOverview,
  SetReserveAutoSweep,
  UpdateReserve,
  WithdrawFromReserve,
} from '../../wailsjs/go/main/App';
import { centsToDecimalString, formatCurrencyFromCents, getCurrencySymbol } from '../utils/currency';
import { formatDisplayDate, t } from '../utils/i18n';
import { formatLocalDate } from '../utils/month';

const props = defineProps({
  currencyCode: {
    type: String,
    default: 'USD',
  },
  refreshKey: {
    type: Number,
    default: 0,
  },
  categories: {
    type: Array,
    default: () => [],
  },
});

const emit = defineEmits(['data-changed']);

const loading = ref(false);
const errorMessage = ref('');
const successMessage = ref('');
const overview = ref({
  reserves: [],
  total_balance_cents: 0,
  average_monthly_expense_cents: 0,
  runway_months: 0,
  auto_sweep_enabled: true,
  auto_sweep_from_month: '',
  movements: [],
  closed_months: [],
  income_transfers_by_tx: {},
});

const adjustDialog = reactive({
  open: false,
  reserve: null,
  balance: '',
  note: '',
});

const withdrawDialog = reactive({
  open: false,
  reserve: null,
  amount: '',
  date: formatLocalDate(),
  category: '',
  description: '',
  note: '',
});

const reserveDialog = reactive({
  open: false,
  editingUuid: '',
  name: '',
  initialBalance: '0',
  target: '',
});

const currencySymbol = computed(() => getCurrencySymbol(props.currencyCode));
const incomeCategoryNames = computed(() => (props.categories || []).filter(c => c.type === 1).map(c => c.name));
const runwayLabel = computed(() => {
  if (!overview.value.average_monthly_expense_cents || overview.value.total_balance_cents <= 0) {
    return 'N/A';
  }
  return t('reserves.runwayMonths', { months: Number(overview.value.runway_months || 0).toFixed(1) });
});

function formatMoney(cents) {
  return formatCurrencyFromCents(cents || 0, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}

function targetPercent(reserve) {
  if (!reserve?.target_cents) return 0;
  return Math.round((Number(reserve.balance_cents || 0) / Number(reserve.target_cents)) * 100);
}

function movementLabel(type) {
  const labels = {
    initial_balance: t('reserves.type.initial'),
    adjustment: t('reserves.type.adjustment'),
    income_transfer: t('reserves.type.incomeTransfer'),
    withdrawal: t('reserves.type.withdrawal'),
    withdrawal_reversal: t('reserves.type.withdrawalReversal'),
    month_close: t('reserves.type.monthClose'),
    month_close_adjustment: t('reserves.type.monthCloseAdjustment'),
  };
  return labels[type] || type;
}

function movementColor(type, amountCents) {
  if (type === 'withdrawal') return 'warning';
  if (type === 'month_close' || type === 'income_transfer') return 'primary';
  if (type === 'month_close_adjustment') return amountCents >= 0 ? 'success' : 'error';
  return amountCents >= 0 ? 'success' : 'error';
}

async function loadData() {
  if (typeof GetReserveOverview !== 'function') return;
  loading.value = true;
  errorMessage.value = '';
  try {
    const data = await GetReserveOverview();
    overview.value = {
      reserves: data?.reserves || [],
      total_balance_cents: data?.total_balance_cents || 0,
      average_monthly_expense_cents: data?.average_monthly_expense_cents || 0,
      runway_months: data?.runway_months || 0,
      auto_sweep_enabled: Boolean(data?.auto_sweep_enabled),
      auto_sweep_from_month: data?.auto_sweep_from_month || '',
      movements: data?.movements || [],
      closed_months: data?.closed_months || [],
      income_transfers_by_tx: data?.income_transfers_by_tx || {},
    };
  } catch (err) {
    console.error('Failed to load reserves:', err);
    errorMessage.value = String(err || 'Could not load reserves.');
  } finally {
    loading.value = false;
  }
}

function openAdjustDialog(reserve) {
  adjustDialog.reserve = reserve;
  adjustDialog.balance = centsToDecimalString(reserve.balance_cents);
  adjustDialog.note = '';
  adjustDialog.open = true;
}

async function submitAdjustBalance() {
  if (!adjustDialog.reserve) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await AdjustReserveBalance(adjustDialog.reserve.uuid, String(adjustDialog.balance ?? '').trim(), adjustDialog.note || '');
    adjustDialog.open = false;
    await loadData();
    emit('data-changed');
    successMessage.value = t('reserves.balanceUpdated');
  } catch (err) {
    errorMessage.value = String(err || 'Could not adjust reserve balance.');
  } finally {
    loading.value = false;
  }
}

function openWithdrawDialog(reserve) {
  withdrawDialog.reserve = reserve;
  withdrawDialog.amount = '';
  withdrawDialog.date = formatLocalDate();
  withdrawDialog.category = incomeCategoryNames.value[0] || '';
  withdrawDialog.description = `Withdrawal from ${reserve.name}`;
  withdrawDialog.note = '';
  withdrawDialog.open = true;
}

async function submitWithdraw() {
  if (!withdrawDialog.reserve) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await WithdrawFromReserve(
      withdrawDialog.reserve.uuid,
      String(withdrawDialog.amount ?? '').trim(),
      withdrawDialog.date,
      withdrawDialog.category,
      withdrawDialog.description,
      withdrawDialog.note,
    );
    withdrawDialog.open = false;
    await loadData();
    emit('data-changed');
    successMessage.value = t('reserves.withdrawSuccess');
  } catch (err) {
    errorMessage.value = String(err || 'Could not withdraw from reserve.');
  } finally {
    loading.value = false;
  }
}

function openCreateDialog() {
  reserveDialog.editingUuid = '';
  reserveDialog.name = '';
  reserveDialog.initialBalance = '0';
  reserveDialog.target = '';
  reserveDialog.open = true;
}

function openEditDialog(reserve) {
  reserveDialog.editingUuid = reserve.uuid;
  reserveDialog.name = reserve.name;
  reserveDialog.initialBalance = '0';
  reserveDialog.target = reserve.target_cents > 0 ? centsToDecimalString(reserve.target_cents) : '';
  reserveDialog.open = true;
}

async function submitReserveForm() {
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    if (reserveDialog.editingUuid) {
      await UpdateReserve(reserveDialog.editingUuid, reserveDialog.name, String(reserveDialog.target ?? '').trim());
      successMessage.value = t('reserves.reserveUpdated');
    } else {
      await CreateReserve(reserveDialog.name, String(reserveDialog.initialBalance ?? '').trim(), String(reserveDialog.target ?? '').trim());
      successMessage.value = t('reserves.reserveCreated');
    }
    reserveDialog.open = false;
    await loadData();
    emit('data-changed');
  } catch (err) {
    errorMessage.value = String(err || 'Could not save reserve.');
  } finally {
    loading.value = false;
  }
}

async function archiveReserve(reserve) {
  if (!confirm(`Archive "${reserve.name}"?`)) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await ArchiveReserve(reserve.uuid);
    await loadData();
    emit('data-changed');
    successMessage.value = t('reserves.reserveArchived');
  } catch (err) {
    errorMessage.value = String(err || 'Could not archive reserve.');
  } finally {
    loading.value = false;
  }
}

async function toggleAutoSweep(enabled) {
  loading.value = true;
  errorMessage.value = '';
  try {
    await SetReserveAutoSweep(Boolean(enabled), '');
    await loadData();
    emit('data-changed');
  } catch (err) {
    errorMessage.value = String(err || 'Could not update auto-sweep setting.');
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
watch(() => props.refreshKey, loadData);
</script>

<style scoped>
.reserve-card {
  border-color: rgba(0, 77, 64, 0.16) !important;
  background: #fbfdfd;
}
</style>
