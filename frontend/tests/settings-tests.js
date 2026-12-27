import assert from 'node:assert/strict';
import { effectScope, reactive } from 'vue';
import { setupComponent } from './component-setup.js';

const scope = effectScope();
try {
  const categories = [
    { uuid: 'cat-1', name: 'Incomes', type: 1, active: true },
    { uuid: 'cat-2', name: 'Subscriptions', type: -1, active: false },
  ];
  const subcategories = [
    { uuid: 'sub-1', name: 'Groceries', active: true },
    { uuid: 'sub-2', name: 'Travel', active: false },
  ];
  const emitted = [];
  const props = reactive({ categoryRefreshKey: 0 });
  let notificationsSupported = true;
  let notificationsEnabled = true;
  const notificationWrites = [];

  const settings = scope.run(() => setupComponent('../src/components/Settings.vue', {
    confirm: () => true,
    ListCategories: async () => categories.map(item => ({ ...item })),
    SoftDeleteCategory: async id => {
      categories.find(item => item.uuid === id).active = false;
    },
    RestoreCategory: async id => {
      categories.find(item => item.uuid === id).active = true;
    },
    ListSettings: async table => {
      assert.equal(table, 'subcategories');
      return subcategories.map(item => ({ ...item }));
    },
    AddSetting: async (_table, name) => {
      if (subcategories.some(item => item.name === name)) {
        throw new Error(`"${name}" is archived; restore it instead of creating a duplicate`);
      }
      subcategories.push({ uuid: 'sub-3', name, active: true });
    },
    UpdateSetting: async (_table, id, name) => {
      subcategories.find(item => item.uuid === id).name = name;
    },
    InactivateSetting: async (_table, id) => {
      subcategories.find(item => item.uuid === id).active = false;
    },
    RestoreSetting: async (_table, id) => {
      subcategories.find(item => item.uuid === id).active = true;
    },
    GetNotificationsEnabled: async () => notificationsEnabled,
    GetNotificationsSupported: async () => notificationsSupported,
    SetNotificationsEnabled: async value => {
      notificationsEnabled = value;
      notificationWrites.push(value);
    },
  }, props, event => emitted.push(event)));

  // Categories tab loads active and archived columns, supports archiving and restoring.
  assert.equal(settings.activeTab.value, 'categories');
  await settings.loadData();
  assert.equal(settings.items.value.length, 2);
  assert.equal(settings.items.value[1].active, false);

  await settings.restoreItem(settings.items.value[1]);
  assert.equal(settings.items.value[1].active, true);
  assert.equal(settings.feedback.color, 'success');
  assert.deepEqual(emitted, ['columns-changed']);

  await settings.inactivateItem(settings.items.value[1]);
  assert.equal(settings.items.value[1].active, false);
  assert.deepEqual(emitted, ['columns-changed', 'columns-changed']);

  // Subcategories tab shows error feedback on duplicate/archived conflicts and restores archived items.
  settings.activeTab.value = 'subcategories';
  await settings.loadData();
  assert.equal(settings.items.value.length, 2);

  settings.openModal();
  settings.form.value.name = '   ';
  await settings.saveItem();
  assert.equal(settings.feedback.color, 'error');
  assert.equal(settings.isModalOpen.value, true);

  settings.form.value.name = 'Travel';
  await settings.saveItem();
  assert.equal(settings.feedback.color, 'error');
  assert.match(settings.feedback.message, /archived/);
  assert.equal(settings.isModalOpen.value, true);
  // Failed saves must not ask the other views to refresh.
  assert.deepEqual(emitted, ['columns-changed', 'columns-changed']);

  await settings.restoreItem(settings.items.value[1]);
  assert.equal(settings.items.value[1].active, true);
  assert.equal(settings.feedback.color, 'success');
  assert.equal(emitted.at(-1), 'settings-changed');

  // Renaming an item reports that existing references were updated and refreshes the other views.
  settings.openModal(settings.items.value[0]);
  assert.equal(settings.form.value.name, 'Groceries');
  settings.form.value.name = ' Supermarket ';
  await settings.saveItem();
  assert.equal(subcategories[0].name, 'Supermarket');
  assert.equal(settings.isModalOpen.value, false);
  assert.equal(settings.feedback.color, 'success');
  assert.match(settings.feedback.message, /transactions and recurring rules were updated/);
  assert.deepEqual(emitted.slice(-2), ['settings-changed', 'settings-changed']);

  // Notifications tab loads support status and blocks toggles on unsupported OSes.
  settings.activeTab.value = 'notifications';
  await settings.loadData();
  assert.equal(settings.notificationsSupported.value, true);
  assert.equal(settings.notificationsEnabled.value, true);
  await settings.saveNotificationsEnabled(false);
  assert.equal(settings.notificationsEnabled.value, false);
  assert.deepEqual(notificationWrites, [false]);

  notificationsSupported = false;
  await settings.loadData();
  assert.equal(settings.notificationsSupported.value, false);
  await settings.saveNotificationsEnabled(true);
  assert.equal(settings.notificationsEnabled.value, false);
  assert.deepEqual(notificationWrites, [false]);
} finally {
  scope.stop();
}

console.log('Settings tests passed: archived items can be restored, renames refresh other views, notifications support is respected, and errors are reported.');
