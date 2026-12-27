<template>
  <v-card-text class="pa-4">
    <v-progress-linear v-if="loading" indeterminate color="primary" class="mb-4" />
    <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="mb-4">{{ errorMessage }}</v-alert>
    <v-alert v-if="successMessage" type="success" variant="tonal" density="compact" class="mb-4" closable @click:close="successMessage = ''">
      {{ successMessage }}
    </v-alert>
    <v-alert v-if="!loading && !errorMessage && plans.length === 0" type="info" variant="tonal">No installment plans.</v-alert>

    <template v-if="plans.length">
      <p class="text-caption text-medium-emphasis mb-3">
        Toggle payment status on active installments, or edit and archive remaining pending installments.
      </p>
      <v-expansion-panels variant="accordion" multiple>
        <v-expansion-panel v-for="plan in plans" :key="plan.id">
          <v-expansion-panel-title>
            <div>
              <div class="font-weight-medium">{{ plan.installments[0].description }}</div>
              <div class="text-caption text-medium-emphasis">
                {{ planSummary(plan) }}
              </div>
            </div>
          </v-expansion-panel-title>
          <v-expansion-panel-text>
            <div v-if="futureEditableCount(plan) > 0 || archivableCount(plan) > 0" class="d-flex flex-wrap justify-end ga-2 mb-3">
              <v-btn
                v-if="futureEditableCount(plan) > 0"
                size="small"
                variant="tonal"
                color="primary"
                prepend-icon="mdi-pencil-box-multiple-outline"
                :disabled="loading"
                @click="openBulkEdit(plan)"
              >
                {{ t('planning.editFuture', { count: futureEditableCount(plan) }) }}
              </v-btn>
              <v-btn
                v-if="archivableCount(plan) > 0"
                size="small"
                variant="tonal"
                color="error"
                prepend-icon="mdi-archive-arrow-down-outline"
                :disabled="loading"
                @click="archiveRemaining(plan)"
              >
                {{ t('planning.archiveRemaining', { count: archivableCount(plan) }) }}
              </v-btn>
            </div>

            <v-table density="compact">
              <thead>
                <tr>
                  <th>Installment</th>
                  <th>Description</th>
                  <th>Date</th>
                  <th class="text-right">Amount</th>
                  <th>Status</th>
                  <th class="text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="installment in plan.installments" :key="installment.id" :class="{ 'archived-installment': !installment.active }">
                  <td>{{ installment.installments }}</td>
                  <td>{{ installment.description }}</td>
                  <td class="text-no-wrap">{{ formatDate(installment.date) }}</td>
                  <td class="text-right text-no-wrap">{{ formatMoney(installment.amount_cents) }}</td>
                  <td>
                    <div class="d-flex flex-wrap ga-1 py-1">
                      <v-chip size="small" variant="tonal" :color="installment.active ? (installment.is_paid ? 'success' : 'warning') : 'grey'">
                        {{ installment.active ? (installment.is_paid ? 'Paid' : 'Pending') : 'Archived' }}
                      </v-chip>
                      <v-chip v-if="installment.reconciled" size="small" variant="tonal" color="primary">Reconciled</v-chip>
                    </div>
                  </td>
                  <td class="text-right text-no-wrap">
                    <v-btn
                      v-if="installment.active"
                      :icon="installment.is_paid ? 'mdi-check-circle' : 'mdi-clock-outline'"
                      :color="installment.is_paid ? 'success' : 'warning'"
                      variant="text"
                      size="small"
                      :title="installment.is_paid ? 'Mark as pending' : 'Mark as paid'"
                      :aria-label="installment.is_paid ? `Mark installment ${installment.installments} as pending` : `Mark installment ${installment.installments} as paid`"
                      :disabled="loading"
                      @click="togglePaid(installment)"
                    ></v-btn>
                    <v-btn
                      v-if="canEdit(installment)"
                      icon="mdi-pencil"
                      color="primary"
                      variant="text"
                      size="small"
                      title="Edit installment"
                      :aria-label="`Edit installment ${installment.installments} for ${installment.description}`"
                      :disabled="loading"
                      @click="editInstallment(installment)"
                    ></v-btn>
                  </td>
                </tr>
              </tbody>
            </v-table>
          </v-expansion-panel-text>
        </v-expansion-panel>
      </v-expansion-panels>
    </template>

    <TransactionModal
      v-if="editingInstallment"
      :model-value="true"
      :transaction="editingInstallment"
      :currency-code="currencyCode"
      edit-installment
      @update:model-value="editingInstallment = null"
      @saved="emit('data-changed')"
    />

    <v-dialog v-model="bulkEditDialogOpen" max-width="600px" :persistent="bulkSaving">
      <v-card>
        <v-card-title>Edit Future Installments</v-card-title>
        <v-card-text>
          <v-alert type="info" variant="tonal" density="compact" class="mb-4">
            Applies to {{ bulkEditTargetCount }} future active, pending, unreconciled
            installment{{ bulkEditTargetCount === 1 ? '' : 's' }}. Amounts, dates, and paid/reconciled installments remain unchanged.
          </v-alert>
          <v-alert v-if="bulkEditError" type="error" variant="tonal" density="compact" class="mb-4">
            {{ bulkEditError }}
          </v-alert>

          <v-row dense>
            <v-col cols="12">
              <v-text-field
                v-model="bulkForm.description"
                label="Description"
                variant="outlined"
                required
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6">
              <v-select
                v-model="bulkForm.category"
                :items="availableCategories"
                label="Category"
                variant="outlined"
                required
              ></v-select>
            </v-col>
            <v-col cols="12" sm="6">
              <v-select
                v-model="bulkForm.subcategory"
                :items="availableSubcategories"
                label="Subcategory"
                variant="outlined"
                clearable
              ></v-select>
            </v-col>
            <v-col cols="12" sm="6">
              <v-select
                v-model="bulkForm.paymentMethod"
                :items="availablePaymentMethods"
                label="Payment Method"
                variant="outlined"
                clearable
              ></v-select>
            </v-col>
            <v-col cols="12" sm="6">
              <v-combobox
                v-model="bulkForm.tags"
                :items="availableTags"
                label="Tags"
                multiple
                chips
                variant="outlined"
              ></v-combobox>
            </v-col>
          </v-row>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" :disabled="bulkSaving" @click="closeBulkEdit">Cancel</v-btn>
          <v-btn color="primary" variant="elevated" :loading="bulkSaving" @click="saveBulkEdit">
            Apply to Future Installments
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-card-text>
</template>

<script setup>
import { onMounted, reactive, ref, watch } from 'vue';
import TransactionModal from './TransactionModal.vue';
import {
  ArchiveRemainingInstallments,
  GetCategories,
  GetInstallmentPlans,
  GetSettings,
  SetTransactionPaid,
  UpdateFutureInstallments,
} from '../../wailsjs/go/main/App';
import { formatCurrencyFromCents } from '../utils/currency';
import { formatDisplayDate, t } from '../utils/i18n';
import { formatLocalDate } from '../utils/month';

const props = defineProps({
  currencyCode: { type: String, default: 'USD' },
  refreshKey: { type: Number, default: 0 },
});
const emit = defineEmits(['data-changed']);

const plans = ref([]);
const editingInstallment = ref(null);
const loading = ref(false);
const errorMessage = ref('');
const successMessage = ref('');
let requestId = 0;

const bulkEditDialogOpen = ref(false);
const bulkEditPlanId = ref('');
const bulkEditTargetCount = ref(0);
const bulkSaving = ref(false);
const bulkEditError = ref('');
const availableCategories = ref([]);
const availableSubcategories = ref([]);
const availablePaymentMethods = ref([]);
const availableTags = ref([]);
const bulkForm = reactive({
  description: '',
  category: '',
  subcategory: '',
  paymentMethod: '',
  tags: [],
});

async function loadPlans() {
  const currentRequest = ++requestId;
  loading.value = true;
  errorMessage.value = '';
  try {
    const results = await GetInstallmentPlans();
    if (currentRequest === requestId) plans.value = results || [];
  } catch (error) {
    if (currentRequest !== requestId) return;
    console.error('Failed to load installment plans:', error);
    errorMessage.value = 'Could not load installment plans.';
  } finally {
    if (currentRequest === requestId) loading.value = false;
  }
}

function canEdit(installment) {
  return installment.active && !installment.is_paid && !installment.reconciled && installment.date > formatLocalDate();
}

function futureEditableCount(plan) {
  return (plan?.installments || []).filter(canEdit).length;
}

function archivableCount(plan) {
  return (plan?.installments || []).filter(item => item.active && !item.is_paid && !item.reconciled).length;
}

function planSummary(plan) {
  const rows = plan?.installments || [];
  if (!rows.length) return '';
  const paidCount = rows.filter(item => item.active && item.is_paid).length;
  const pendingCount = rows.filter(item => item.active && !item.is_paid).length;
  const archivedCount = rows.filter(item => !item.active).length;
  const parts = [`${rows.length} installments`, formatDisplayDate(rows[0].date), `${paidCount} paid`, `${pendingCount} pending`];
  if (archivedCount > 0) parts.push(`${archivedCount} archived`);
  return parts.join(' · ');
}

function editInstallment(installment) {
  if (!loading.value && canEdit(installment)) editingInstallment.value = installment;
}

async function togglePaid(installment) {
  if (loading.value || !installment?.active) return;
  if (installment.is_paid && installment.reconciled && !confirm('This installment is reconciled. Marking it as pending will also remove its reconciliation status. Continue?')) {
    return;
  }
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await SetTransactionPaid(installment.id, !installment.is_paid);
    await loadPlans();
    emit('data-changed');
  } catch (error) {
    console.error('Failed to update installment payment status:', error);
    errorMessage.value = 'Could not update the installment payment status.';
  } finally {
    loading.value = false;
  }
}

async function loadBulkEditOptions() {
  const [categories, subcategories, paymentMethods, tags] = await Promise.all([
    GetCategories(),
    GetSettings('subcategories'),
    GetSettings('payment_methods'),
    GetSettings('tags'),
  ]);
  availableCategories.value = (categories || []).map(item => item.name);
  availableSubcategories.value = (subcategories || []).map(item => item.name);
  availablePaymentMethods.value = (paymentMethods || []).map(item => item.name);
  availableTags.value = (tags || []).map(item => item.name);
}

async function openBulkEdit(plan) {
  if (loading.value) return;
  const editable = (plan?.installments || []).filter(canEdit);
  if (editable.length === 0) return;

  const sample = editable[0];
  bulkEditPlanId.value = plan.id;
  bulkEditTargetCount.value = editable.length;
  bulkEditError.value = '';
  bulkForm.description = sample.description || '';
  bulkForm.category = sample.category || '';
  bulkForm.subcategory = sample.subcategory || '';
  bulkForm.paymentMethod = sample.payment_method || '';
  bulkForm.tags = String(sample.tags || '')
    .split(',')
    .map(tag => tag.trim())
    .filter(Boolean);
  bulkEditDialogOpen.value = true;

  try {
    await loadBulkEditOptions();
  } catch (error) {
    console.error('Failed to load bulk edit options:', error);
    bulkEditError.value = 'Could not load the transaction options.';
  }
}

function closeBulkEdit() {
  if (bulkSaving.value) return;
  bulkEditDialogOpen.value = false;
  bulkEditPlanId.value = '';
  bulkEditTargetCount.value = 0;
  bulkEditError.value = '';
}

async function saveBulkEdit() {
  if (bulkSaving.value) return;
  const description = (bulkForm.description || '').trim();
  if (!description || !bulkForm.category) {
    bulkEditError.value = 'Description and category are required.';
    return;
  }
  bulkSaving.value = true;
  bulkEditError.value = '';
  errorMessage.value = '';
  successMessage.value = '';
  const tags = Array.isArray(bulkForm.tags) ? bulkForm.tags.join(', ') : String(bulkForm.tags || '');
  try {
    const updatedCount = await UpdateFutureInstallments(
      bulkEditPlanId.value,
      description,
      bulkForm.category,
      bulkForm.subcategory || '',
      bulkForm.paymentMethod || '',
      tags,
    );
    bulkEditDialogOpen.value = false;
    await loadPlans();
    emit('data-changed');
    successMessage.value = `${updatedCount} future installment${updatedCount === 1 ? '' : 's'} updated.`;
  } catch (error) {
    console.error('Failed to update future installments:', error);
    bulkEditError.value = 'Could not update future installments. ' + String(error);
  } finally {
    bulkSaving.value = false;
  }
}

async function archiveRemaining(plan) {
  if (loading.value) return;
  const count = archivableCount(plan);
  if (count === 0) return;
  const name = plan.installments[0]?.description || 'this plan';
  if (!confirm(`Archive ${count} remaining pending installment${count === 1 ? '' : 's'} of “${name}”? Paid and reconciled installments will remain intact.`)) {
    return;
  }
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const archivedCount = await ArchiveRemainingInstallments(plan.id);
    await loadPlans();
    emit('data-changed');
    successMessage.value = `${archivedCount} remaining installment${archivedCount === 1 ? '' : 's'} archived.`;
  } catch (error) {
    console.error('Failed to archive remaining installments:', error);
    errorMessage.value = 'Could not archive the remaining installments. ' + String(error);
  } finally {
    loading.value = false;
  }
}

function formatMoney(cents) {
  return formatCurrencyFromCents(cents, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}

onMounted(loadPlans);
watch(() => props.refreshKey, loadPlans);
</script>

<style scoped>
.archived-installment {
  opacity: 0.65;
}
</style>
