<template>
  <v-dialog :model-value="modelValue" max-width="1200" persistent @update:model-value="emit('update:modelValue', $event)">
    <v-card>
      <v-card-title class="d-flex align-center pa-4">
        <v-icon icon="mdi-bank-transfer-in" class="mr-2"></v-icon>
        Import Bank Statement
        <v-spacer></v-spacer>
        <v-btn icon="mdi-close" variant="text" aria-label="Close" :disabled="loading" @click="closeDialog"></v-btn>
      </v-card-title>
      <v-divider></v-divider>

      <v-card-text class="pa-4">
        <v-alert type="info" variant="tonal" density="compact" class="mb-4">
          Review every row before importing. Prisma never changes financial data during the preview.
        </v-alert>

        <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="mb-4">
          {{ errorMessage }}
        </v-alert>

        <template v-if="stage === 'file'">
          <div class="text-h6 mb-3">1. Select the CSV file</div>
          <v-file-input
            v-model="selectedFile"
            label="Bank statement CSV"
            accept=".csv,text/csv,text/plain"
            prepend-icon="mdi-file-delimited-outline"
            variant="outlined"
            show-size
          ></v-file-input>
          <v-row dense>
            <v-col cols="12" sm="6">
              <v-select
                v-model="delimiter"
                :items="delimiterOptions"
                item-title="title"
                item-value="value"
                label="Column separator"
                variant="outlined"
              ></v-select>
            </v-col>
            <v-col cols="12" sm="6">
              <v-checkbox v-model="hasHeader" label="The first row contains column names"></v-checkbox>
            </v-col>
          </v-row>
        </template>

        <template v-else-if="stage === 'mapping'">
          <div class="d-flex align-center mb-3">
            <div class="text-h6">2. Map statement columns</div>
            <v-spacer></v-spacer>
            <v-chip size="small" variant="tonal">{{ inspection.headers.length }} columns detected</v-chip>
          </div>

          <v-row dense>
            <v-col cols="12" md="4">
              <v-select v-model="parseOptions.date_column" :items="columnItems" label="Date column" variant="outlined"></v-select>
            </v-col>
            <v-col cols="12" md="4">
              <v-select v-model="parseOptions.description_column" :items="columnItems" label="Description column" variant="outlined"></v-select>
            </v-col>
            <v-col cols="12" md="4">
              <v-select
                v-model="parseOptions.date_format"
                :items="dateFormatOptions"
                item-title="title"
                item-value="value"
                label="Date format"
                variant="outlined"
              ></v-select>
            </v-col>
          </v-row>

          <v-radio-group v-model="parseOptions.amount_mode" inline label="Amount columns" class="mb-2">
            <v-radio label="One signed amount column" value="signed"></v-radio>
            <v-radio label="Separate debit and credit columns" value="debit_credit"></v-radio>
          </v-radio-group>

          <v-alert v-if="parseOptions.amount_mode === 'signed'" type="info" variant="tonal" density="compact" class="mb-3">
            Positive values are imported as income. Negative values are imported as expenses.
          </v-alert>

          <v-row dense>
            <v-col v-if="parseOptions.amount_mode === 'signed'" cols="12" md="6">
              <v-select v-model="parseOptions.amount_column" :items="columnItems" label="Amount column" variant="outlined"></v-select>
            </v-col>
            <template v-else>
              <v-col cols="12" md="3">
                <v-select v-model="parseOptions.debit_column" :items="optionalColumnItems" label="Debit column" variant="outlined"></v-select>
              </v-col>
              <v-col cols="12" md="3">
                <v-select v-model="parseOptions.credit_column" :items="optionalColumnItems" label="Credit column" variant="outlined"></v-select>
              </v-col>
            </template>
            <v-col cols="12" md="6">
              <v-select
                v-model="parseOptions.decimal_separator"
                :items="decimalOptions"
                item-title="title"
                item-value="value"
                label="Decimal separator"
                variant="outlined"
              ></v-select>
            </v-col>
          </v-row>

          <div class="text-subtitle-1 font-weight-bold mb-2">Defaults for new transactions</div>
          <v-row dense>
            <v-col cols="12" md="6">
              <v-select
                v-model="importOptions.income_category"
                :items="incomeCategories"
                item-title="name"
                item-value="name"
                label="Income category"
                variant="outlined"
              ></v-select>
            </v-col>
            <v-col cols="12" md="6">
              <v-select
                v-model="importOptions.expense_category"
                :items="expenseCategories"
                item-title="name"
                item-value="name"
                label="Expense category"
                variant="outlined"
              ></v-select>
            </v-col>
            <v-col cols="12" md="4">
              <v-select
                v-model="importOptions.subcategory"
                :items="availableSubcategories"
                label="Subcategory (optional)"
                variant="outlined"
                clearable
              ></v-select>
            </v-col>
            <v-col cols="12" md="4">
              <v-select
                v-model="importOptions.payment_method"
                :items="availablePaymentMethods"
                label="Payment method (optional)"
                variant="outlined"
                clearable
              ></v-select>
            </v-col>
            <v-col cols="12" md="4">
              <v-combobox
                v-model="defaultTags"
                :items="availableTags"
                label="Tags (optional)"
                multiple
                chips
                variant="outlined"
              ></v-combobox>
            </v-col>
          </v-row>

          <div class="text-caption text-medium-emphasis mb-2">Sample rows</div>
          <div class="sample-table mb-3">
            <v-table density="compact">
              <thead><tr><th v-for="header in inspection.headers" :key="header">{{ header }}</th></tr></thead>
              <tbody>
                <tr v-for="(row, rowIndex) in inspection.sample_rows" :key="rowIndex">
                  <td v-for="(value, columnIndex) in row" :key="columnIndex">{{ value }}</td>
                </tr>
              </tbody>
            </v-table>
          </div>
        </template>

        <template v-else>
          <div class="d-flex flex-wrap align-center ga-2 mb-3">
            <div class="text-h6">3. Review and confirm</div>
            <v-spacer></v-spacer>
            <v-chip color="primary" variant="tonal">{{ actionableCount }} selected</v-chip>
            <v-chip v-if="duplicateCount" color="grey" variant="tonal">{{ duplicateCount }} duplicates</v-chip>
            <v-chip v-if="preview.errors.length" color="error" variant="tonal">{{ preview.errors.length }} rejected</v-chip>
          </div>

          <v-alert v-if="preview.errors.length" type="warning" variant="tonal" density="compact" class="mb-3">
            <div class="font-weight-bold mb-1">Rows requiring correction</div>
            <div v-for="rowError in preview.errors" :key="rowError.row_number">
              Row {{ rowError.row_number }}: {{ rowError.message }}
            </div>
          </v-alert>

          <div class="preview-table">
            <v-table fixed-header height="440px" density="compact">
              <thead>
                <tr>
                  <th>Row</th>
                  <th>Date</th>
                  <th>Description</th>
                  <th>Type</th>
                  <th class="text-right">Amount</th>
                  <th style="min-width: 190px;">Action</th>
                  <th style="min-width: 240px;">Match or category</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in preview.rows" :key="row.fingerprint" :class="{ 'duplicate-row': row.duplicate }">
                  <td>{{ row.row_number }}</td>
                  <td>{{ formatDate(row.date) }}</td>
                  <td>{{ row.description }}</td>
                  <td>
                    <v-chip :color="row.type === 1 ? 'success' : 'warning'" size="x-small" variant="tonal">
                      {{ row.type === 1 ? 'Income' : 'Expense' }}
                    </v-chip>
                  </td>
                  <td class="text-right">{{ formatMoney(row.amount_cents) }}</td>
                  <td>
                    <v-select
                      :model-value="row.action"
                      :items="actionOptions(row)"
                      item-title="title"
                      item-value="value"
                      density="compact"
                      variant="outlined"
                      hide-details
                      :aria-label="`Action for row ${row.row_number}`"
                      :disabled="row.duplicate || loading"
                      @update:model-value="setRowAction(row, $event)"
                    ></v-select>
                  </td>
                  <td>
                    <span v-if="row.duplicate">Already imported</span>
                    <div v-else-if="row.action === 'import'">
                      <div class="d-flex align-center ga-1">
                        <v-select
                          :model-value="categoryForRow(row)"
                          :items="categoriesForRow(row)"
                          item-title="name"
                          item-value="name"
                          label="Category"
                          :aria-label="`Category for row ${row.row_number}`"
                          density="compact"
                          variant="outlined"
                          hide-details
                          :disabled="loading"
                          @update:model-value="row.category = $event"
                        ></v-select>
                        <v-btn
                          icon="mdi-tune-variant"
                          variant="text"
                          size="small"
                          :color="hasRowMetadataOverride(row) ? 'primary' : 'grey'"
                          :aria-label="`Edit details for row ${row.row_number}`"
                          title="Edit subcategory, payment method, and tags"
                          :disabled="loading"
                          @click="openRowDetails(row)"
                        ></v-btn>
                      </div>
                      <div v-if="rowMetadataSummary(row)" class="text-caption text-medium-emphasis mt-1">
                        {{ rowMetadataSummary(row) }}
                      </div>
                    </div>
                    <v-select
                      v-else-if="row.action === 'reconcile' && row.candidates?.length > 1"
                      v-model="row.matched_transaction_id"
                      :items="matchOptions(row)"
                      label="Choose a match"
                      :aria-label="`Match for row ${row.row_number}`"
                      density="compact"
                      variant="outlined"
                      hide-details
                      :disabled="loading"
                    ></v-select>
                    <span v-else-if="row.matched_reconciled">Already reconciled: {{ row.matched_description }}</span>
                    <span v-else-if="row.candidates?.length === 1">
                      {{ row.candidates[0].description }}
                      <span v-if="row.candidates[0].date && row.candidates[0].date !== row.date" class="text-medium-emphasis">
                        ({{ formatDate(row.candidates[0].date) }})
                      </span>
                      <span v-if="conflictingRowNumber(row, row.candidates[0].transaction_id) !== undefined" class="text-medium-emphasis">
                        (selected for row {{ conflictingRowNumber(row, row.candidates[0].transaction_id) }})
                      </span>
                    </span>
                    <span v-else-if="row.candidates?.length > 1" class="text-medium-emphasis">
                      {{ row.candidates.length }} possible matches
                    </span>
                    <span v-else class="text-medium-emphasis">No matching transaction</span>
                  </td>
                </tr>
              </tbody>
            </v-table>
          </div>
        </template>
      </v-card-text>

      <v-divider></v-divider>
      <v-card-actions class="pa-4">
        <v-btn v-if="stage !== 'file'" variant="text" :disabled="loading" @click="goBack">Back</v-btn>
        <v-spacer></v-spacer>
        <v-btn variant="text" :disabled="loading" @click="closeDialog">Cancel</v-btn>
        <v-btn
          v-if="stage === 'file'"
          color="primary"
          :loading="loading"
          :disabled="!selectedFile"
          @click="inspectFile"
        >
          Continue
        </v-btn>
        <v-btn
          v-else-if="stage === 'mapping'"
          color="primary"
          :loading="loading"
          :disabled="!mappingIsValid"
          @click="previewStatement"
        >
          Preview
        </v-btn>
        <v-btn
          v-else
          color="primary"
          :loading="loading"
          :disabled="!canConfirmImport"
          @click="importStatement"
        >
          Confirm Import
        </v-btn>
      </v-card-actions>
    </v-card>

    <v-dialog v-model="rowDetailsDialogOpen" max-width="520px">
      <v-card>
        <v-card-title>Row {{ editingRow?.row_number }} Details</v-card-title>
        <v-card-subtitle v-if="editingRow" class="pb-2">
          {{ editingRow.description }} · {{ formatMoney(editingRow.amount_cents) }}
        </v-card-subtitle>
        <v-card-text>
          <v-row dense>
            <v-col cols="12">
              <v-select
                v-model="rowDetailsForm.subcategory"
                :items="availableSubcategories"
                label="Subcategory (optional)"
                variant="outlined"
                clearable
              ></v-select>
            </v-col>
            <v-col cols="12">
              <v-select
                v-model="rowDetailsForm.paymentMethod"
                :items="availablePaymentMethods"
                label="Payment method (optional)"
                variant="outlined"
                clearable
              ></v-select>
            </v-col>
            <v-col cols="12">
              <v-combobox
                v-model="rowDetailsForm.tags"
                :items="availableTags"
                label="Tags (optional)"
                multiple
                chips
                variant="outlined"
              ></v-combobox>
            </v-col>
          </v-row>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="resetRowDetails">Use Defaults</v-btn>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="closeRowDetails">Cancel</v-btn>
          <v-btn color="primary" variant="elevated" @click="saveRowDetails">Apply</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-dialog>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue';
import { GetSettings, ImportStatementRows, InspectStatementCSV, PreviewStatementCSV } from '../../wailsjs/go/main/App';
import { formatCurrencyFromCents } from '../utils/currency';
import { formatDisplayDate } from '../utils/i18n';

const props = defineProps({
  modelValue: Boolean,
  categories: { type: Array, default: () => [] },
  currencyCode: { type: String, default: 'USD' },
});
const emit = defineEmits(['update:modelValue', 'imported']);

const delimiterOptions = [
  { title: 'Detect automatically', value: 'auto' },
  { title: 'Comma (,)', value: 'comma' },
  { title: 'Semicolon (;)', value: 'semicolon' },
  { title: 'Tab', value: 'tab' },
];
const dateFormatOptions = [
  { title: 'YYYY-MM-DD', value: 'yyyy-mm-dd' },
  { title: 'MM/DD/YYYY', value: 'mm/dd/yyyy' },
  { title: 'DD/MM/YYYY', value: 'dd/mm/yyyy' },
  { title: 'MM-DD-YYYY', value: 'mm-dd-yyyy' },
  { title: 'DD-MM-YYYY', value: 'dd-mm-yyyy' },
];
const decimalOptions = [
  { title: 'Detect automatically', value: 'auto' },
  { title: 'Dot (1,234.56)', value: 'dot' },
  { title: 'Comma (1.234,56)', value: 'comma' },
];

const stage = ref('file');
const selectedFile = ref(null);
const fileContent = ref('');
const delimiter = ref('auto');
const hasHeader = ref(true);
const loading = ref(false);
const errorMessage = ref('');
const inspection = ref(emptyInspection());
const preview = ref({ rows: [], errors: [] });

const parseOptions = reactive({
  delimiter: 'auto', has_header: true, date_column: -1, description_column: -1,
  amount_mode: 'signed', amount_column: -1, debit_column: -1, credit_column: -1,
  date_format: 'yyyy-mm-dd', decimal_separator: 'auto',
});
const importOptions = reactive({
  income_category: '', expense_category: '', subcategory: '', payment_method: '', tags: '',
});
const defaultTags = ref([]);
const availableSubcategories = ref([]);
const availablePaymentMethods = ref([]);
const availableTags = ref([]);
const rowDetailsDialogOpen = ref(false);
const editingRow = ref(null);
const rowDetailsForm = reactive({
  subcategory: '',
  paymentMethod: '',
  tags: [],
});

const incomeCategories = computed(() => props.categories.filter(category => category.type === 1));
const expenseCategories = computed(() => props.categories.filter(category => category.type === -1));
const columnItems = computed(() => inspection.value.headers.map((header, index) => ({ title: header, value: index })));
const optionalColumnItems = computed(() => [{ title: 'Not used', value: -1 }, ...columnItems.value]);
const actionableCount = computed(() => preview.value.rows.filter(row => row.action !== 'skip').length);
const duplicateCount = computed(() => preview.value.rows.filter(row => row.duplicate).length);
const reconciliationSelections = computed(() => new Map(
  preview.value.rows.filter(row => row.action === 'reconcile' && row.matched_transaction_id)
    .map(row => [row.matched_transaction_id, row.row_number]),
));

const mappingIsValid = computed(() => (
  parseOptions.date_column >= 0
  && parseOptions.description_column >= 0
  && (
    (parseOptions.amount_mode === 'signed' && parseOptions.amount_column >= 0)
    || (parseOptions.amount_mode === 'debit_credit' && (parseOptions.debit_column >= 0 || parseOptions.credit_column >= 0))
  )
));
const canConfirmImport = computed(() => actionableCount.value > 0 && preview.value.rows.every(row => {
  if (row.action === 'import') {
    return categoriesForRow(row).some(category => category.name === categoryForRow(row));
  }
  if (row.action === 'reconcile') {
    return row.candidates?.some(candidate => candidate.transaction_id === row.matched_transaction_id)
      && conflictingRowNumber(row, row.matched_transaction_id) === undefined;
  }
  return true;
}));

function emptyInspection() {
  return { headers: [], sample_rows: [] };
}

function initializeCategories() {
  if (!incomeCategories.value.some(category => category.name === importOptions.income_category)) {
    importOptions.income_category = incomeCategories.value[0]?.name || '';
  }
  if (!expenseCategories.value.some(category => category.name === importOptions.expense_category)) {
    importOptions.expense_category = expenseCategories.value[0]?.name || '';
  }
}

function categoriesForRow(row) {
  return row.type === 1 ? incomeCategories.value : expenseCategories.value;
}

function categoryForRow(row) {
  return row.category || (row.type === 1 ? importOptions.income_category : importOptions.expense_category);
}

function parseTagList(value) {
  return String(value || '')
    .split(',')
    .map(tag => tag.trim())
    .filter(Boolean);
}

function effectiveSubcategory(row) {
  return Object.hasOwn(row, 'subcategory') ? (row.subcategory || '') : (importOptions.subcategory || '');
}

function effectivePaymentMethod(row) {
  return Object.hasOwn(row, 'payment_method') ? (row.payment_method || '') : (importOptions.payment_method || '');
}

function effectiveTags(row) {
  return Object.hasOwn(row, 'tags') ? (row.tags || '') : (importOptions.tags || '');
}

function hasRowMetadataOverride(row) {
  return Object.hasOwn(row, 'subcategory') || Object.hasOwn(row, 'payment_method') || Object.hasOwn(row, 'tags');
}

function rowMetadataSummary(row) {
  return [effectiveSubcategory(row), effectivePaymentMethod(row), effectiveTags(row)].filter(Boolean).join(' · ');
}

function openRowDetails(row) {
  editingRow.value = row;
  rowDetailsForm.subcategory = effectiveSubcategory(row);
  rowDetailsForm.paymentMethod = effectivePaymentMethod(row);
  rowDetailsForm.tags = parseTagList(effectiveTags(row));
  rowDetailsDialogOpen.value = true;
}

function closeRowDetails() {
  rowDetailsDialogOpen.value = false;
  editingRow.value = null;
}

function saveRowDetails() {
  if (!editingRow.value) return;
  const row = editingRow.value;
  const subcategory = (rowDetailsForm.subcategory || '').trim();
  const paymentMethod = (rowDetailsForm.paymentMethod || '').trim();
  const tags = Array.isArray(rowDetailsForm.tags)
    ? rowDetailsForm.tags.map(tag => String(tag || '').trim()).filter(Boolean).join(', ')
    : String(rowDetailsForm.tags || '').trim();

  if (subcategory !== (importOptions.subcategory || '').trim()) row.subcategory = subcategory;
  else delete row.subcategory;

  if (paymentMethod !== (importOptions.payment_method || '').trim()) row.payment_method = paymentMethod;
  else delete row.payment_method;

  if (tags !== (importOptions.tags || '').trim()) row.tags = tags;
  else delete row.tags;

  closeRowDetails();
}

function resetRowDetails() {
  if (!editingRow.value) return;
  delete editingRow.value.subcategory;
  delete editingRow.value.payment_method;
  delete editingRow.value.tags;
  closeRowDetails();
}

async function loadSettingOptions() {
  if (typeof GetSettings !== 'function') return;
  try {
    const [subcategories, paymentMethods, tags] = await Promise.all([
      GetSettings('subcategories'),
      GetSettings('payment_methods'),
      GetSettings('tags'),
    ]);
    availableSubcategories.value = (subcategories || []).map(item => item.name);
    availablePaymentMethods.value = (paymentMethods || []).map(item => item.name);
    availableTags.value = (tags || []).map(item => item.name);
  } catch (error) {
    console.error('Failed to load statement setting options:', error);
  }
}

async function inspectFile() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const file = Array.isArray(selectedFile.value) ? selectedFile.value[0] : selectedFile.value;
    if (!file) throw new Error('Select a CSV file.');
    fileContent.value = await file.text();
    inspection.value = await InspectStatementCSV(fileContent.value, delimiter.value, hasHeader.value);
    parseOptions.delimiter = inspection.value.delimiter;
    parseOptions.has_header = hasHeader.value;
    parseOptions.date_column = inspection.value.detected_date_column;
    parseOptions.description_column = inspection.value.detected_description_column;
    parseOptions.amount_column = inspection.value.detected_amount_column;
    parseOptions.debit_column = inspection.value.detected_debit_column;
    parseOptions.credit_column = inspection.value.detected_credit_column;
    parseOptions.date_format = inspection.value.detected_date_format || 'yyyy-mm-dd';
    parseOptions.amount_mode = parseOptions.amount_column >= 0 ? 'signed' : 'debit_credit';
    initializeCategories();
    await loadSettingOptions();
    stage.value = 'mapping';
  } catch (error) {
    console.error('Failed to inspect statement:', error);
    errorMessage.value = String(error);
  } finally {
    loading.value = false;
  }
}

async function previewStatement() {
  loading.value = true;
  errorMessage.value = '';
  try {
    preview.value = await PreviewStatementCSV(fileContent.value, { ...parseOptions });
    stage.value = 'preview';
  } catch (error) {
    console.error('Failed to preview statement:', error);
    errorMessage.value = String(error);
  } finally {
    loading.value = false;
  }
}

async function importStatement() {
  if (loading.value || !canConfirmImport.value) return;
  loading.value = true;
  errorMessage.value = '';
  try {
    const entries = preview.value.rows.map(({ candidates, ...entry }) => entry);
    const result = await ImportStatementRows(entries, {
      ...importOptions,
      subcategory: importOptions.subcategory || '',
      payment_method: importOptions.payment_method || '',
      tags: importOptions.tags || '',
    });
    emit('imported', result);
    closeDialog();
  } catch (error) {
    console.error('Failed to import statement:', error);
    errorMessage.value = String(error);
  } finally {
    loading.value = false;
  }
}

function conflictingRowNumber(row, transactionId) {
  const selectedRow = reconciliationSelections.value.get(transactionId);
  return selectedRow === row.row_number ? undefined : selectedRow;
}

function matchOptions(row) {
  return row.candidates.map(candidate => {
    const conflictingRow = conflictingRowNumber(row, candidate.transaction_id);
    const subtitle = [candidate.date, candidate.category, candidate.subcategory, candidate.payment_method, candidate.transaction_id.slice(0, 8)];
    if (conflictingRow !== undefined) subtitle.push(`Selected for row ${conflictingRow}`);
    return {
      title: candidate.description,
      value: candidate.transaction_id,
      props: { disabled: conflictingRow !== undefined, subtitle: subtitle.filter(Boolean).join(' · ') },
    };
  });
}

function actionOptions(row) {
  if (row.duplicate) return [{ title: 'Skip duplicate', value: 'skip' }];
  const options = [];
  if (row.candidates?.some(candidate => conflictingRowNumber(row, candidate.transaction_id) === undefined)) {
    options.push({ title: 'Reconcile existing', value: 'reconcile' });
  }
  options.push({ title: 'Import as new', value: 'import' });
  options.push({ title: 'Skip', value: 'skip' });
  return options;
}

function setRowAction(row, action) {
  if (action === 'reconcile') {
    const available = row.candidates?.filter(candidate => conflictingRowNumber(row, candidate.transaction_id) === undefined) || [];
    if (!available.some(candidate => candidate.transaction_id === row.matched_transaction_id)) {
      row.matched_transaction_id = row.candidates?.length === 1 ? available[0]?.transaction_id || '' : '';
    }
  }
  row.action = action;
}

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}

function goBack() {
  errorMessage.value = '';
  stage.value = stage.value === 'preview' ? 'mapping' : 'file';
}

function closeDialog() {
  emit('update:modelValue', false);
}

function resetDialog() {
  stage.value = 'file';
  selectedFile.value = null;
  fileContent.value = '';
  delimiter.value = 'auto';
  hasHeader.value = true;
  errorMessage.value = '';
  inspection.value = emptyInspection();
  preview.value = { rows: [], errors: [] };
  importOptions.subcategory = '';
  importOptions.payment_method = '';
  importOptions.tags = '';
  defaultTags.value = [];
  rowDetailsDialogOpen.value = false;
  editingRow.value = null;
}

watch(defaultTags, value => {
  importOptions.tags = (value || []).map(tag => String(tag || '').trim()).filter(Boolean).join(', ');
}, { deep: true });

watch(() => props.modelValue, isOpen => {
  if (isOpen) {
    resetDialog();
    initializeCategories();
    loadSettingOptions();
  }
});
watch(() => props.categories, initializeCategories, { deep: true });
</script>

<style scoped>
.sample-table,
.preview-table {
  overflow-x: auto;
  border: 1px solid rgba(0, 0, 0, 0.12);
  border-radius: 4px;
}

.duplicate-row {
  opacity: 0.6;
}
</style>
