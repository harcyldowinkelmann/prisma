<template>
  <v-container fluid class="pa-4">
    <v-card rounded="lg">
      <v-card-title class="pa-4">
        <div class="text-h5">{{ t('planning.title') }}</div>
        <div class="text-body-2 text-medium-emphasis">
          {{ t('planning.subtitle') }}
        </div>
      </v-card-title>

      <v-tabs v-model="activeSection" color="primary">
        <v-tab value="budgets">{{ t('planning.budgetsTab') }}</v-tab>
        <v-tab value="recurring">{{ t('planning.recurringTab') }}</v-tab>
        <v-tab value="installments">{{ t('planning.installmentsTab') }}</v-tab>
        <v-tab value="reserves">{{ t('planning.reservesTab') }}</v-tab>
      </v-tabs>
      <v-divider></v-divider>

      <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="ma-4 mb-0">
        {{ errorMessage }}
      </v-alert>
      <v-alert v-if="successMessage" type="success" variant="tonal" density="compact" class="ma-4 mb-0">
        {{ successMessage }}
      </v-alert>
      <v-progress-linear v-if="loading" indeterminate color="primary"></v-progress-linear>

      <v-window v-model="activeSection">
        <v-window-item value="budgets">
          <v-card-text class="pa-4">
            <div class="d-flex flex-wrap align-center ga-2 mb-4">
              <div>
                <div class="text-h6">{{ budgetPeriodTitle }}</div>
                <div class="text-caption text-medium-emphasis">Active expenses, whether paid or pending, count toward the limit.</div>
              </div>
              <v-spacer></v-spacer>
              <v-btn
                v-if="expenseCategories.length > 0"
                prepend-icon="mdi-content-copy"
                variant="tonal"
                size="small"
                :loading="loading"
                @click="copyPreviousMonthBudgets"
              >
                {{ t('planning.copyPreviousMonth') }}
              </v-btn>
              <v-btn icon="mdi-chevron-left" variant="text" aria-label="Previous month" @click="changeBudgetMonth(-1)"></v-btn>
              <v-btn prepend-icon="mdi-calendar-today" variant="text" @click="goToCurrentBudgetMonth">{{ t('metrics.currentMonth') }}</v-btn>
              <v-btn icon="mdi-chevron-right" variant="text" aria-label="Next month" @click="changeBudgetMonth(1)"></v-btn>
            </div>

            <v-row dense class="mb-4">
              <v-col v-for="card in budgetCards" :key="card.title" cols="12" sm="4">
                <v-card :color="card.color" variant="tonal" class="pa-3 fill-height">
                  <div class="text-caption">{{ card.title }}</div>
                  <div class="text-h6 font-weight-bold">{{ card.value }}</div>
                </v-card>
              </v-col>
            </v-row>

            <v-alert v-if="expenseCategories.length === 0" type="info" variant="tonal">
              Add an expense category before creating a budget.
            </v-alert>

            <v-table v-else class="budget-table">
              <thead>
                <tr>
                  <th>Category</th>
                  <th style="min-width: 190px;">Monthly Limit</th>
                  <th class="text-right">Spent</th>
                  <th class="text-right">Remaining</th>
                  <th style="min-width: 180px;">Usage</th>
                  <th class="text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="category in expenseCategories" :key="category.uuid">
                  <td class="font-weight-medium">{{ category.name }}</td>
                  <td>
                    <v-text-field
                      v-model="budgetInputs[category.name]"
                      :prefix="currencySymbol"
                      type="number"
                      min="0.01"
                      step="0.01"
                      density="compact"
                      variant="outlined"
                      hide-details
                      placeholder="0.00"
                    ></v-text-field>
                  </td>
                  <td class="text-right">{{ hasBudget(category.name) ? formatMoney(summaryFor(category.name).spent_cents) : '—' }}</td>
                  <td
                    class="text-right font-weight-medium"
                    :class="summaryFor(category.name).over_budget ? 'text-error' : ''"
                  >
                    {{ hasBudget(category.name) ? formatMoney(summaryFor(category.name).remaining_cents) : '—' }}
                  </td>
                  <td>
                    <template v-if="hasBudget(category.name)">
                      <div class="d-flex align-center ga-2">
                        <v-progress-linear
                          :model-value="Math.min(summaryFor(category.name).percentage_used, 100)"
                          :color="summaryFor(category.name).over_budget ? 'error' : 'primary'"
                          rounded
                        ></v-progress-linear>
                        <span class="text-caption budget-percentage">{{ formatPercentage(summaryFor(category.name).percentage_used) }}</span>
                      </div>
                    </template>
                    <span v-else class="text-caption text-medium-emphasis">Not set</span>
                  </td>
                  <td class="text-right text-no-wrap">
                    <v-btn
                      icon="mdi-content-save"
                      size="small"
                      variant="text"
                      color="primary"
                      title="Save budget"
                      aria-label="Save budget"
                      @click="saveCategoryBudget(category.name)"
                    ></v-btn>
                    <v-btn
                      v-if="hasBudget(category.name)"
                      icon="mdi-delete-outline"
                      size="small"
                      variant="text"
                      color="error"
                      title="Delete budget"
                      aria-label="Delete budget"
                      @click="deleteCategoryBudget(category.name)"
                    ></v-btn>
                  </td>
                </tr>
              </tbody>
            </v-table>
          </v-card-text>
        </v-window-item>

        <v-window-item value="recurring">
          <v-card-text class="pa-4">
            <v-expansion-panels ref="recurringPanel" v-model="recurringFormPanel" class="mb-5">
              <v-expansion-panel value="form">
                <v-expansion-panel-title>
                  <div class="d-flex align-center">
                    <v-icon icon="mdi-calendar-sync" class="mr-2"></v-icon>
                    {{ editingScheduleId ? 'Edit Recurring Rule' : 'New Recurring Transaction' }}
                  </div>
                </v-expansion-panel-title>
                <v-expansion-panel-text>
                  <v-alert type="info" variant="tonal" density="compact" class="mb-4">
                    {{ editingScheduleId
                      ? 'Changes apply to new occurrences from today and after the last generated occurrence.'
                      : 'Missing occurrences are created through the end of the current month.' }}
                  </v-alert>
                  <v-row dense>
                    <v-col cols="12" md="6">
                      <v-text-field v-model="recurringForm.description" label="Description" variant="outlined"></v-text-field>
                    </v-col>
                    <v-col cols="12" md="3">
                      <v-text-field
                        v-model="recurringForm.amount"
                        :label="`Amount (${currencyCode})`"
                        :prefix="currencySymbol"
                        type="number"
                        min="0.01"
                        step="0.01"
                        variant="outlined"
                      ></v-text-field>
                    </v-col>
                    <v-col cols="12" md="3">
                      <v-select
                        v-model="recurringForm.frequency"
                        :items="frequencyOptions"
                        item-title="title"
                        item-value="value"
                        label="Frequency"
                        variant="outlined"
                      ></v-select>
                    </v-col>
                    <v-col cols="12" md="3">
                      <v-text-field v-model="recurringForm.startDate" label="Start Date" type="date" variant="outlined"></v-text-field>
                    </v-col>
                    <v-col cols="12" md="3">
                      <v-text-field v-model="recurringForm.endDate" label="End Date (optional)" type="date" variant="outlined" clearable></v-text-field>
                    </v-col>
                    <v-col cols="12" md="6">
                      <v-select
                        v-model="recurringForm.category"
                        :items="categories"
                        item-title="name"
                        item-value="name"
                        label="Category"
                        variant="outlined"
                      ></v-select>
                    </v-col>
                    <v-col cols="12" md="4">
                      <v-select v-model="recurringForm.subcategory" :items="subcategories" label="Subcategory" variant="outlined" clearable></v-select>
                    </v-col>
                    <v-col cols="12" md="4">
                      <v-select v-model="recurringForm.paymentMethod" :items="paymentMethods" label="Payment Method" variant="outlined" clearable></v-select>
                    </v-col>
                    <v-col cols="12" md="4">
                      <v-combobox v-model="recurringForm.tags" :items="tags" label="Tags" multiple chips variant="outlined"></v-combobox>
                    </v-col>
                    <v-col cols="12">
                      <v-checkbox
                        v-model="recurringForm.isPaid"
                        label="Generate occurrences as paid"
                        color="primary"
                        hide-details
                      ></v-checkbox>
                    </v-col>
                  </v-row>
                  <div class="d-flex justify-end ga-2 mt-3">
                    <v-btn v-if="editingScheduleId" variant="text" :disabled="loading" @click="resetRecurringForm">Cancel</v-btn>
                    <v-btn color="primary" prepend-icon="mdi-content-save" :loading="loading" @click="saveRecurringSchedule">
                      {{ editingScheduleId ? 'Save Changes' : 'Save Recurring Rule' }}
                    </v-btn>
                  </div>
                </v-expansion-panel-text>
              </v-expansion-panel>
            </v-expansion-panels>

            <div class="d-flex flex-wrap align-center ga-2 mb-3">
              <div>
                <div class="text-h6">Recurring Rules</div>
              </div>
              <v-spacer></v-spacer>
              <v-form class="d-flex flex-wrap align-center ga-2" @submit.prevent="generateThroughDate">
                <v-text-field
                  v-model="generationThroughDate"
                  class="generation-date"
                  label="Generate through"
                  type="date"
                  variant="outlined"
                  density="compact"
                  hide-details
                  :disabled="loading"
                ></v-text-field>
                <v-btn type="submit" variant="tonal" prepend-icon="mdi-refresh" :loading="loading" :disabled="!generationThroughDate">
                  Generate Occurrences
                </v-btn>
              </v-form>
            </div>

            <v-alert v-if="recurringSchedules.length === 0" type="info" variant="tonal">
              No recurring rules.
            </v-alert>
            <v-table v-else>
              <thead>
                <tr>
                  <th>Description</th>
                  <th>Category</th>
                  <th>Frequency</th>
                  <th>Period</th>
                  <th>Status</th>
                  <th class="text-right">Amount</th>
                  <th class="text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="schedule in recurringSchedules" :key="schedule.uuid">
                  <td>
                    <div class="font-weight-medium">{{ schedule.description }}</div>
                    <div class="text-caption text-medium-emphasis">
                      {{ [schedule.subcategory, schedule.payment_method, schedule.tags].filter(Boolean).join(' • ') }}
                    </div>
                  </td>
                  <td>{{ schedule.category }}</td>
                  <td class="text-capitalize">{{ schedule.frequency }}</td>
                  <td>{{ formatDate(schedule.start_date) }} → {{ schedule.end_date ? formatDate(schedule.end_date) : 'No end date' }}</td>
                  <td>
                    <v-chip :color="schedule.active ? 'success' : undefined" size="small" variant="tonal">
                      {{ schedule.active ? 'Active' : 'Stopped' }}
                    </v-chip>
                  </td>
                  <td class="text-right">{{ formatMoney(schedule.amount_cents) }}</td>
                  <td class="text-right">
                    <v-btn
                      icon="mdi-pencil"
                      color="primary"
                      variant="text"
                      title="Edit recurring rule"
                      :aria-label="`Edit ${schedule.description}`"
                      :disabled="loading"
                      @click="editSchedule(schedule)"
                    ></v-btn>
                    <v-btn
                      v-if="schedule.active"
                      icon="mdi-stop-circle-outline"
                      color="error"
                      variant="text"
                      title="Stop recurring rule"
                      aria-label="Stop recurring rule"
                      :disabled="loading"
                      @click="stopSchedule(schedule)"
                    ></v-btn>
                    <v-btn
                      v-else
                      icon="mdi-play-circle-outline"
                      color="success"
                      variant="text"
                      title="Reactivate recurring rule"
                      :aria-label="`Reactivate ${schedule.description}`"
                      :disabled="loading"
                      @click="reactivateSchedule(schedule)"
                    ></v-btn>
                  </td>
                </tr>
              </tbody>
            </v-table>
          </v-card-text>
        </v-window-item>
        <v-window-item value="installments">
          <InstallmentPlans :currency-code="currencyCode" :refresh-key="refreshKey" @data-changed="emit('data-changed')" />
        </v-window-item>
        <v-window-item value="reserves">
          <Reserves
            :currency-code="currencyCode"
            :refresh-key="refreshKey"
            :categories="categories"
            @data-changed="emit('data-changed')"
          />
        </v-window-item>
      </v-window>
    </v-card>
  </v-container>
</template>

<script setup>
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue';
import InstallmentPlans from './InstallmentPlans.vue';
import Reserves from './Reserves.vue';
import {
  AddRecurringSchedule,
  CopyBudgetsFromPreviousMonth,
  DeleteBudget,
  GenerateRecurringTransactions,
  GetBudgetSummaries,
  GetCategories,
  GetRecurringSchedules,
  GetSettings,
  ReactivateRecurringSchedule,
  SaveBudget,
  StopRecurringSchedule,
  UpdateRecurringSchedule,
} from '../../wailsjs/go/main/App';
import { centsToDecimalString, formatCurrencyFromCents, getCurrencySymbol } from '../utils/currency';
import { formatDisplayDate, formatMonthYear, t } from '../utils/i18n';

const props = defineProps({
  currencyCode: { type: String, default: 'USD' },
  refreshKey: { type: Number, default: 0 },
  categoryRefreshKey: { type: Number, default: 0 },
  sectionRequest: { type: Object, default: null },
});
const emit = defineEmits(['data-changed']);

const activeSection = ref('budgets');
watch(() => props.sectionRequest, request => {
  if (request?.section) {
    activeSection.value = request.section;
  }
});
const selectedBudgetMonth = ref(startOfMonth(new Date()));
const generationThroughDate = ref(endOfCurrentMonth());
const categories = ref([]);
const budgetSummaries = ref([]);
const budgetInputs = reactive({});
const recurringSchedules = ref([]);
const subcategories = ref([]);
const paymentMethods = ref([]);
const tags = ref([]);
const recurringPanel = ref(null);
const recurringFormPanel = ref(null);
const editingScheduleId = ref(null);
const loading = ref(false);
const errorMessage = ref('');
const successMessage = ref('');
let planningRequestId = 0;
let budgetRequestId = 0;

const recurringForm = reactive({
  description: '', amount: '', startDate: localDate(new Date()), endDate: '',
  frequency: 'monthly', category: '', subcategory: '', paymentMethod: '', tags: [], isPaid: false,
});

const frequencyOptions = [
  { title: 'Weekly', value: 'weekly' },
  { title: 'Monthly', value: 'monthly' },
  { title: 'Yearly', value: 'yearly' },
];

const currencySymbol = computed(() => getCurrencySymbol(props.currencyCode));
const expenseCategories = computed(() => categories.value.filter(category => category.type === -1));
const budgetMonth = computed(() => localDate(selectedBudgetMonth.value).slice(0, 7));
const budgetPeriodTitle = computed(() => formatMonthYear(selectedBudgetMonth.value));
const previousBudgetPeriodTitle = computed(() => formatMonthYear(
  new Date(selectedBudgetMonth.value.getFullYear(), selectedBudgetMonth.value.getMonth() - 1, 1),
));
const totalBudgetCents = computed(() => budgetSummaries.value.reduce((total, item) => total + Number(item.limit_cents || 0), 0));
const totalSpentCents = computed(() => budgetSummaries.value.reduce((total, item) => total + Number(item.spent_cents || 0), 0));
const budgetCards = computed(() => [
  { title: t('planning.totalBudget'), value: formatMoney(totalBudgetCents.value), color: 'primary' },
  { title: t('planning.budgetedSpending'), value: formatMoney(totalSpentCents.value), color: 'warning' },
  {
    title: t('planning.remaining'),
    value: formatMoney(totalBudgetCents.value - totalSpentCents.value),
    color: totalSpentCents.value > totalBudgetCents.value && totalBudgetCents.value > 0 ? 'error' : 'success',
  },
]);

function startOfMonth(date) {
  return new Date(date.getFullYear(), date.getMonth(), 1);
}

function localDate(date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function endOfCurrentMonth() {
  const today = new Date();
  return localDate(new Date(today.getFullYear(), today.getMonth() + 1, 0));
}

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}

function formatPercentage(value) {
  return `${Number(value || 0).toFixed(1)}%`;
}

function summaryFor(categoryName) {
  return budgetSummaries.value.find(item => item.category === categoryName) || {
    limit_cents: 0, spent_cents: 0, remaining_cents: 0, percentage_used: 0, over_budget: false,
  };
}

function hasBudget(categoryName) {
  return budgetSummaries.value.some(item => item.category === categoryName);
}

async function loadPlanningData() {
  const requestId = ++planningRequestId;
  loading.value = true;
  errorMessage.value = '';
  try {
    const [categoryResults, subcategoryResults, paymentResults, tagResults, scheduleResults] = await Promise.all([
      GetCategories(), GetSettings('subcategories'), GetSettings('payment_methods'), GetSettings('tags'), GetRecurringSchedules(),
    ]);
    if (requestId !== planningRequestId) return;
    categories.value = categoryResults || [];
    subcategories.value = (subcategoryResults || []).map(item => item.name);
    paymentMethods.value = (paymentResults || []).map(item => item.name);
    tags.value = (tagResults || []).map(item => item.name);
    recurringSchedules.value = scheduleResults || [];
    if (!recurringForm.category && !editingScheduleId.value) {
      recurringForm.category = categories.value[0]?.name || '';
    } else if (!categories.value.some(category => category.name === recurringForm.category)) {
      recurringForm.category = '';
    }
    await loadBudgets();
  } catch (error) {
    if (requestId !== planningRequestId) return;
    console.error('Failed to load planning data:', error);
    errorMessage.value = 'Could not load planning data.';
  } finally {
    if (requestId === planningRequestId) loading.value = false;
  }
}

async function loadBudgets() {
  const requestId = ++budgetRequestId;
  const results = await GetBudgetSummaries(budgetMonth.value);
  if (requestId !== budgetRequestId) return;
  budgetSummaries.value = results || [];
  for (const category of expenseCategories.value) {
    const summary = summaryFor(category.name);
    budgetInputs[category.name] = hasBudget(category.name) ? centsToDecimalString(summary.limit_cents) : '';
  }
}

async function saveCategoryBudget(categoryName) {
  const amount = String(budgetInputs[categoryName] || '').trim();
  if (!/^(?:\d+|\d*\.\d{1,2})$/.test(amount) || /^0*(?:\.0{1,2})?$/.test(amount)) {
    errorMessage.value = 'Enter a positive budget with at most two decimal places.';
    return;
  }
  loading.value = true;
  errorMessage.value = '';
  try {
    await SaveBudget(budgetMonth.value, categoryName, amount);
    await loadBudgets();
    successMessage.value = `${categoryName} budget saved.`;
  } catch (error) {
    console.error('Failed to save budget:', error);
    errorMessage.value = 'Could not save the budget.';
  } finally {
    loading.value = false;
  }
}

async function deleteCategoryBudget(categoryName) {
  if (!confirm(`Delete the ${categoryName} budget for ${budgetPeriodTitle.value}?`)) return;
  loading.value = true;
  errorMessage.value = '';
  try {
    await DeleteBudget(budgetMonth.value, categoryName);
    await loadBudgets();
    successMessage.value = `${categoryName} budget deleted.`;
  } catch (error) {
    console.error('Failed to delete budget:', error);
    errorMessage.value = 'Could not delete the budget.';
  } finally {
    loading.value = false;
  }
}

async function copyPreviousMonthBudgets() {
  if (loading.value) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const copiedCount = await CopyBudgetsFromPreviousMonth(budgetMonth.value);
    await loadBudgets();
    successMessage.value = copiedCount > 0
      ? `Copied ${copiedCount} budget${copiedCount === 1 ? '' : 's'} from ${previousBudgetPeriodTitle.value}.`
      : `All budgets from ${previousBudgetPeriodTitle.value} are already set for ${budgetPeriodTitle.value}.`;
  } catch (error) {
    console.error('Failed to copy previous month budgets:', error);
    errorMessage.value = 'Could not copy budgets from the previous month. ' + String(error);
  } finally {
    loading.value = false;
  }
}

async function changeBudgetMonth(offset) {
  selectedBudgetMonth.value = new Date(
    selectedBudgetMonth.value.getFullYear(), selectedBudgetMonth.value.getMonth() + offset, 1,
  );
  await loadBudgets();
}

async function goToCurrentBudgetMonth() {
  selectedBudgetMonth.value = startOfMonth(new Date());
  await loadBudgets();
}

function editSchedule(schedule) {
  editingScheduleId.value = schedule.uuid;
  Object.assign(recurringForm, {
    description: schedule.description,
    amount: centsToDecimalString(schedule.amount_cents),
    startDate: schedule.start_date,
    endDate: schedule.end_date,
    frequency: schedule.frequency,
    category: categories.value.some(category => category.name === schedule.category) ? schedule.category : '',
    subcategory: schedule.subcategory,
    paymentMethod: schedule.payment_method,
    tags: schedule.tags.split(',').map(tag => tag.trim()).filter(Boolean),
    isPaid: schedule.is_paid,
  });
  errorMessage.value = '';
  successMessage.value = '';
  recurringFormPanel.value = 'form';
  nextTick(() => recurringPanel.value?.$el?.scrollIntoView({ block: 'nearest' }));
}

async function saveRecurringSchedule() {
  if (loading.value) return;
  const amount = String(recurringForm.amount || '').trim();
  const validAmount = /^(?:\d+|\d*\.\d{1,2})$/.test(amount) && !/^0*(?:\.0{1,2})?$/.test(amount);
  if (!recurringForm.description.trim() || !validAmount || !recurringForm.startDate || !recurringForm.category) {
    errorMessage.value = 'Description, amount, start date, and category are required.';
    return;
  }
  if (recurringForm.endDate && recurringForm.endDate < recurringForm.startDate) {
    errorMessage.value = 'End date must not be before the start date.';
    return;
  }
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  const scheduleId = editingScheduleId.value;
  try {
    const fields = [
      recurringForm.description.trim(), amount, recurringForm.startDate, recurringForm.endDate || '',
      recurringForm.frequency, recurringForm.category, recurringForm.subcategory || '',
      recurringForm.paymentMethod || '', recurringForm.tags.join(', '), recurringForm.isPaid,
    ];
    if (scheduleId) {
      await UpdateRecurringSchedule(scheduleId, ...fields);
    } else {
      await AddRecurringSchedule(...fields);
    }
    resetRecurringForm();
    recurringSchedules.value = await GetRecurringSchedules() || [];
    successMessage.value = scheduleId ? 'Recurring rule updated.' : 'Recurring rule added.';
    emit('data-changed');
  } catch (error) {
    console.error('Failed to save recurring rule:', error);
    errorMessage.value = 'Could not save the recurring rule. ' + String(error);
  } finally {
    loading.value = false;
  }
}

async function stopSchedule(schedule) {
  if (loading.value || !confirm(`Stop the recurring rule “${schedule.description}”? Existing transactions will remain.`)) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await StopRecurringSchedule(schedule.uuid);
    recurringSchedules.value = await GetRecurringSchedules() || [];
    successMessage.value = 'Recurring rule stopped.';
  } catch (error) {
    console.error('Failed to stop recurring rule:', error);
    errorMessage.value = 'Could not stop the recurring rule.';
  } finally {
    loading.value = false;
  }
}

async function reactivateSchedule(schedule) {
  if (loading.value || !confirm(`Reactivate “${schedule.description}”? Generation resumes from today and after the last generated occurrence.`)) return;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    await ReactivateRecurringSchedule(schedule.uuid);
    recurringSchedules.value = await GetRecurringSchedules() || [];
    successMessage.value = 'Recurring rule reactivated.';
    emit('data-changed');
  } catch (error) {
    console.error('Failed to reactivate recurring rule:', error);
    errorMessage.value = 'Could not reactivate the recurring rule. ' + String(error);
  } finally {
    loading.value = false;
  }
}

async function generateThroughDate() {
  if (loading.value || !generationThroughDate.value) return;
  const throughDate = generationThroughDate.value;
  loading.value = true;
  errorMessage.value = '';
  successMessage.value = '';
  try {
    const generatedCount = await GenerateRecurringTransactions(throughDate);
    successMessage.value = `${generatedCount} missing occurrence${generatedCount === 1 ? '' : 's'} generated through ${throughDate}.`;
    if (generatedCount > 0) emit('data-changed');
  } catch (error) {
    console.error('Failed to generate recurring transactions:', error);
    errorMessage.value = 'Could not generate recurring transactions. ' + String(error);
  } finally {
    loading.value = false;
  }
}

function resetRecurringForm() {
  editingScheduleId.value = null;
  recurringForm.description = '';
  recurringForm.amount = '';
  recurringForm.startDate = localDate(new Date());
  recurringForm.endDate = '';
  recurringForm.frequency = 'monthly';
  recurringForm.category = categories.value[0]?.name || '';
  recurringForm.subcategory = '';
  recurringForm.paymentMethod = '';
  recurringForm.tags = [];
  recurringForm.isPaid = false;
  recurringFormPanel.value = null;
}

onMounted(loadPlanningData);
watch([() => props.refreshKey, () => props.categoryRefreshKey], ([, categoryKey], [, previousCategoryKey]) => {
  if (categoryKey !== previousCategoryKey) return loadPlanningData();
  return loadBudgets();
});
</script>

<style scoped>
.generation-date {
  min-width: 180px;
}

.budget-table {
  overflow-x: auto;
}

.budget-percentage {
  min-width: 50px;
  text-align: right;
}
</style>
