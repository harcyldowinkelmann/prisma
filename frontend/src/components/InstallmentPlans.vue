<template>
  <v-card-text class="pa-4">
    <v-progress-linear v-if="loading" indeterminate color="primary" class="mb-4" />
    <v-alert v-if="errorMessage" type="error" variant="tonal" class="mb-4">{{ errorMessage }}</v-alert>
    <v-alert v-else-if="!loading && plans.length === 0" type="info" variant="tonal">No installment plans.</v-alert>

    <template v-if="plans.length">
      <p class="text-caption text-medium-emphasis mb-3">
        Edit future installments that are active, pending, and unreconciled.
      </p>
      <v-expansion-panels variant="accordion" multiple>
        <v-expansion-panel v-for="plan in plans" :key="plan.id">
          <v-expansion-panel-title>
            <div>
              <div class="font-weight-medium">{{ plan.installments[0].description }}</div>
              <div class="text-caption text-medium-emphasis">
                {{ plan.installments.length }} installments · {{ plan.installments[0].date }}
              </div>
            </div>
          </v-expansion-panel-title>
          <v-expansion-panel-text>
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
                <tr v-for="installment in plan.installments" :key="installment.id">
                  <td>{{ installment.installments }}</td>
                  <td>{{ installment.description }}</td>
                  <td class="text-no-wrap">{{ installment.date }}</td>
                  <td class="text-right text-no-wrap">{{ formatMoney(installment.amount_cents) }}</td>
                  <td>
                    <div class="d-flex flex-wrap ga-1 py-1">
                      <v-chip size="small" variant="tonal" :color="installment.active && installment.is_paid ? 'success' : undefined">
                        {{ installment.active ? (installment.is_paid ? 'Paid' : 'Pending') : 'Archived' }}
                      </v-chip>
                      <v-chip v-if="installment.reconciled" size="small" variant="tonal" color="primary">Reconciled</v-chip>
                    </div>
                  </td>
                  <td class="text-right">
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
  </v-card-text>
</template>

<script setup>
import { onMounted, ref, watch } from 'vue';
import TransactionModal from './TransactionModal.vue';
import { GetInstallmentPlans } from '../../wailsjs/go/main/App';
import { formatCurrencyFromCents } from '../utils/currency';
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
let requestId = 0;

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

function editInstallment(installment) {
  if (!loading.value && canEdit(installment)) editingInstallment.value = installment;
}

function formatMoney(cents) {
  return formatCurrencyFromCents(cents, props.currencyCode);
}

onMounted(loadPlans);
watch(() => props.refreshKey, loadPlans);
</script>
