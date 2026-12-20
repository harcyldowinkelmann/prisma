import assert from 'node:assert/strict';
import { effectScope } from 'vue';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  const candidates = [
    { transaction_id: 'match-a', description: 'Card charge A', category: 'Fixed Expenses', subcategory: 'Bills', payment_method: 'Card' },
    { transaction_id: 'match-b', description: 'Card charge B', category: 'Variable Expenses' },
  ];
  const calls = [];
  const events = [];
  const dialog = scope.run(() => setupComponent('../src/components/StatementImportDialog.vue', {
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
  await dialog.previewStatement();
  const [first, second, inherited, override, income, duplicate] = dialog.preview.value.rows;
  assert.equal(dialog.stage.value, 'preview');
  assert.deepEqual(dialog.actionOptions(duplicate).map(option => option.value), ['skip']);
  assert.equal(dialog.categoryForRow(inherited), 'Fixed Expenses');
  assert.deepEqual(dialog.categoriesForRow(income).map(category => category.name), ['Incomes']);
  assert.deepEqual(dialog.categoriesForRow(override).map(category => category.name), ['Fixed Expenses', 'Variable Expenses']);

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
  assert.equal(calls[0].options.expense_category, 'Fixed Expenses');
  assert.equal(calls[0].entries[3].category, 'Variable Expenses');
  assert.equal(calls[0].entries[4].category, 'Incomes');
  assert.deepEqual(events.map(([event]) => event), ['imported', 'update:modelValue']);
} finally {
  scope.stop();
}

console.log('Statement review tests passed: manual matches, row categories and confirmation validation.');
