import assert from 'node:assert/strict';
import { effectScope } from 'vue';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  const candidates = [
    { transaction_id: 'match-a', description: 'Card charge A', date: '2026-08-25', category: 'Fixed Expenses', subcategory: 'Bills', payment_method: 'Card' },
    { transaction_id: 'match-b', description: 'Card charge B', date: '2026-08-27', category: 'Variable Expenses' },
  ];
  const calls = [];
  const events = [];
  const dialog = scope.run(() => setupComponent('../src/components/StatementImportDialog.vue', {
    GetSettings: async table => ({
      subcategories: [{ name: 'Bills' }, { name: 'Coffee' }],
      payment_methods: [{ name: 'Card' }, { name: 'PIX' }],
      tags: [{ name: 'statement' }, { name: 'work' }],
    }[table] || []),
    PreviewStatementCSV: async () => ({
      rows: [
        { row_number: 2, type: -1, action: 'skip', candidates },
        { row_number: 3, type: -1, action: 'skip', candidates },
        { row_number: 4, type: -1, action: 'import' },
        { row_number: 5, type: -1, action: 'import' },
        { row_number: 6, type: 1, action: 'import' },
        { row_number: 7, type: -1, action: 'skip', duplicate: true },
      ],
      errors: [],
    }),
    ImportStatementRows: async (entries, options) => {
      calls.push({ entries, options });
      return { imported_count: 3, reconciled_count: 2, skipped_count: 1 };
    },
  }, {
    modelValue: true,
    categories: [
      { name: 'Fixed Expenses', type: -1 },
      { name: 'Variable Expenses', type: -1 },
      { name: 'Incomes', type: 1 },
    ],
  }, (event, value) => events.push([event, value])));

  dialog.initializeCategories();
  await dialog.loadSettingOptions();
  assert.deepEqual(dialog.availableSubcategories.value, ['Bills', 'Coffee']);
  assert.deepEqual(dialog.availablePaymentMethods.value, ['Card', 'PIX']);
  assert.deepEqual(dialog.availableTags.value, ['statement', 'work']);

  dialog.importOptions.subcategory = 'Bills';
  dialog.importOptions.payment_method = 'Card';
  dialog.defaultTags.value = ['statement'];
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(dialog.importOptions.tags, 'statement');

  await dialog.previewStatement();
  const [first, second, inherited, override, income, duplicate] = dialog.preview.value.rows;
  assert.equal(dialog.stage.value, 'preview');
  assert.match(dialog.matchOptions(first)[0].props.subtitle, /2026-08-25/);
  assert.deepEqual(dialog.actionOptions(duplicate).map(option => option.value), ['skip']);
  assert.equal(dialog.categoryForRow(inherited), 'Fixed Expenses');
  assert.equal(dialog.rowMetadataSummary(inherited), 'Bills · Card · statement');
  assert.equal(dialog.hasRowMetadataOverride(inherited), false);
  assert.deepEqual(dialog.categoriesForRow(income).map(category => category.name), ['Incomes']);
  assert.deepEqual(dialog.categoriesForRow(override).map(category => category.name), ['Fixed Expenses', 'Variable Expenses']);

  // Override per-row metadata on one row, reset another back to defaults.
  dialog.openRowDetails(override);
  assert.equal(dialog.rowDetailsDialogOpen.value, true);
  assert.equal(dialog.rowDetailsForm.subcategory, 'Bills');
  dialog.rowDetailsForm.subcategory = 'Coffee';
  dialog.rowDetailsForm.paymentMethod = 'PIX';
  dialog.rowDetailsForm.tags = ['work'];
  dialog.saveRowDetails();
  assert.equal(dialog.rowDetailsDialogOpen.value, false);
  assert.equal(dialog.hasRowMetadataOverride(override), true);
  assert.equal(dialog.rowMetadataSummary(override), 'Coffee · PIX · work');

  dialog.openRowDetails(income);
  dialog.rowDetailsForm.subcategory = '';
  dialog.saveRowDetails();
  assert.equal(income.subcategory, '');
  dialog.openRowDetails(income);
  dialog.resetRowDetails();
  assert.equal(dialog.hasRowMetadataOverride(income), false);

  dialog.setRowAction(first, 'reconcile');
  assert.equal(dialog.canConfirmImport.value, false);
  await dialog.importStatement();
  assert.equal(calls.length, 0);
  first.matched_transaction_id = 'match-a';
  assert.equal(dialog.matchOptions(second)[0].props.disabled, true);
  assert.match(dialog.matchOptions(second)[0].props.subtitle, /Selected for row 2/);
  dialog.setRowAction(second, 'reconcile');
  second.matched_transaction_id = 'match-a';
  assert.equal(dialog.canConfirmImport.value, false);
  second.matched_transaction_id = 'match-b';
  assert.equal(dialog.canConfirmImport.value, true);

  dialog.setRowAction(first, 'skip');
  assert.equal(dialog.matchOptions(second)[0].props.disabled, false);
  second.matched_transaction_id = 'match-a';
  dialog.setRowAction(first, 'reconcile');
  assert.equal(first.matched_transaction_id, '');
  first.matched_transaction_id = 'match-b';

  override.category = 'Incomes';
  assert.equal(dialog.canConfirmImport.value, false);
  override.category = 'Variable Expenses';
  income.category = 'Incomes';
  dialog.importOptions.income_category = '';
  assert.equal(dialog.canConfirmImport.value, true);

  await dialog.importStatement();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].entries[0].matched_transaction_id, 'match-b');
  assert.equal(calls[0].entries[1].matched_transaction_id, 'match-a');
  assert.equal('candidates' in calls[0].entries[0], false);
  assert.equal(calls[0].entries[2].category, undefined);
  assert.equal(calls[0].entries[2].subcategory, undefined);
  assert.equal(calls[0].options.expense_category, 'Fixed Expenses');
  assert.equal(calls[0].options.subcategory, 'Bills');
  assert.equal(calls[0].options.payment_method, 'Card');
  assert.equal(calls[0].options.tags, 'statement');
  assert.equal(calls[0].entries[3].category, 'Variable Expenses');
  assert.equal(calls[0].entries[3].subcategory, 'Coffee');
  assert.equal(calls[0].entries[3].payment_method, 'PIX');
  assert.equal(calls[0].entries[3].tags, 'work');
  assert.equal(calls[0].entries[4].category, 'Incomes');
  assert.deepEqual(events.map(([event]) => event), ['imported', 'update:modelValue']);
} finally {
  scope.stop();
}

console.log('Statement review tests passed: settings selectors, per-row metadata, near-date match display, manual matches, and validation.');
