import { ref } from 'vue';

export const DEFAULT_LOCALE = 'en-US';

export const SUPPORTED_LOCALES = [
  { code: 'en-US', name: 'English (US)' },
  { code: 'pt-BR', name: 'Português (Brasil)' },
];

const supportedCodes = new Set(SUPPORTED_LOCALES.map(item => item.code));

export const currentLocale = ref(DEFAULT_LOCALE);

export function getLocale() {
  return currentLocale.value;
}

export function setLocale(code) {
  currentLocale.value = supportedCodes.has(code) ? code : DEFAULT_LOCALE;
  return currentLocale.value;
}

export function formatDisplayDate(isoDate, locale = currentLocale.value) {
  if (!isoDate) return '';
  const parts = String(isoDate).split('-');
  if (parts.length !== 3) return String(isoDate);
  const year = Number(parts[0]);
  const month = Number(parts[1]);
  const day = Number(parts[2]);
  if (!year || !month || !day) return String(isoDate);
  try {
    return new Intl.DateTimeFormat(locale || DEFAULT_LOCALE, {
      day: '2-digit',
      month: '2-digit',
      year: 'numeric',
    }).format(new Date(year, month - 1, day));
  } catch {
    return `${parts[1]}/${parts[2]}/${parts[0]}`;
  }
}

export function formatMonthYear(date, locale = currentLocale.value) {
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) return '';
  try {
    const formatted = new Intl.DateTimeFormat(locale || DEFAULT_LOCALE, {
      month: 'long',
      year: 'numeric',
    }).format(date);
    return formatted.charAt(0).toUpperCase() + formatted.slice(1);
  } catch {
    return '';
  }
}

export function formatShortMonthYear(yearMonth, locale = currentLocale.value) {
  const [year, month] = String(yearMonth || '').split('-').map(Number);
  if (!year || !month) return String(yearMonth || '');
  try {
    const formatted = new Intl.DateTimeFormat(locale || DEFAULT_LOCALE, {
      month: 'short',
      year: 'numeric',
    }).format(new Date(year, month - 1, 1));
    return formatted.charAt(0).toUpperCase() + formatted.slice(1);
  } catch {
    return String(yearMonth);
  }
}

const messages = {
  'en-US': {
    // Navigation
    'nav.dashboard': 'Dashboard',
    'nav.metrics': 'Metrics & Reports',
    'nav.transactions': 'All Transactions',
    'nav.planning': 'Planning',
    'nav.settings': 'Settings',

    // Dashboard & Metrics
    'dashboard.addColumn': 'Add Column',
    'metrics.title': '{period} Metrics',
    'metrics.currentMonth': 'Current Month',
    'metrics.receivedIncome': 'Received Income',
    'metrics.paidExpenses': 'Paid Expenses',
    'metrics.actualBalance': 'Actual Balance',
    'metrics.pendingExpenses': 'Pending Expenses',
    'metrics.expectedBalance': 'Expected Balance',
    'metrics.incomeSpent': 'Income Spent',

    // Columns / Body
    'column.allTransactions': 'All transactions',
    'column.paid': 'Paid',
    'column.pending': 'Pending',
    'column.archived': 'Archived',
    'column.reconciled': 'Reconciled',
    'column.unreconciled': 'Unreconciled',
    'column.noTransactions': 'No transactions.',
    'column.noFilteredTransactions': 'No transactions match this filter.',
    'column.total': 'Total',
    'column.filteredTotal': 'Filtered total',
    'common.edit': 'Edit',
    'common.archive': 'Archive',
    'common.restore': 'Restore',
    'common.cancel': 'Cancel',
    'common.save': 'Save',
    'common.close': 'Close',
    'common.clear': 'Clear',
    'common.from': 'From',
    'common.to': 'To',

    // All Transactions
    'transactions.title': 'All Transactions',
    'transactions.importStatement': 'Import Statement',
    'transactions.newTransaction': 'New Transaction',
    'transactions.search': 'Search transactions',
    'transactions.category': 'Category',
    'transactions.subcategory': 'Subcategory',
    'transactions.paymentMethod': 'Payment Method',
    'transactions.tag': 'Tag',
    'transactions.reconciliation': 'Reconciliation',
    'transactions.status': 'Status',
    'transactions.minAmount': 'Min amount',
    'transactions.maxAmount': 'Max amount',
    'transactions.perPage': 'Per page',
    'transactions.clearFilters': 'Clear Filters',
    'transactions.markPaid': 'Mark Paid',
    'transactions.markPending': 'Mark Pending',
    'transactions.reconcile': 'Reconcile',
    'transactions.unreconcile': 'Unreconcile',
    'transactions.empty': 'No transactions match the selected filters.',

    // Planning
    'planning.title': 'Planning',
    'planning.subtitle': 'Plan category limits, installment purchases, and recurring transactions.',
    'planning.budgetsTab': 'Monthly Budgets',
    'planning.recurringTab': 'Recurring Transactions',
    'planning.installmentsTab': 'Installment Plans',
    'planning.copyPreviousMonth': 'Copy Previous Month',
    'planning.totalBudget': 'Total Budget',
    'planning.budgetedSpending': 'Budgeted Spending',
    'planning.remaining': 'Remaining',
    'planning.editFuture': 'Edit Future ({count})',
    'planning.archiveRemaining': 'Archive Remaining ({count})',

    // Reports
    'reports.expensesTab': 'Expenses',
    'reports.incomeTab': 'Income',
    'reports.cashflowTab': 'Cash Flow',
    'reports.spendingOverview': 'Spending Overview',
    'reports.incomeOverview': 'Income Overview',
    'reports.cashflowOverview': 'Cash Flow & Monthly Trend',
    'reports.applyPeriod': 'Apply Period',
    'reports.months6': '6 Months',
    'reports.months12': '12 Months',
    'reports.totalExpenses': 'Total Expenses',
    'reports.totalIncome': 'Total Income',
    'reports.received': 'Received',
    'reports.savingsRate': 'Savings Rate',

    // Settings
    'settings.columns': 'Columns',
    'settings.subcategories': 'Subcategories',
    'settings.paymentMethods': 'Payment Methods',
    'settings.tags': 'Tags',
    'settings.currency': 'Currency',
    'settings.language': 'Language & Region',
    'settings.notifications': 'Notifications',
    'settings.data': 'Data Management',
    'settings.languageTitle': 'Language & Region',
    'settings.languageSubtitle': 'Choose the language and regional date and currency formatting used throughout Prisma.',
    'settings.languageLabel': 'Language & Date Format',
    'settings.languageHint': 'Changes interface text, date format (MM/DD/YYYY or DD/MM/YYYY), and number separators.',
    'settings.languageSaved': 'Language changed to {name}.',
    'settings.languageSaveError': 'Could not save the language preference.',
    'settings.languageLoadError': 'Could not load the language preference.',
  },
  'pt-BR': {
    // Navigation
    'nav.dashboard': 'Painel',
    'nav.metrics': 'Métricas e Relatórios',
    'nav.transactions': 'Todas as Transações',
    'nav.planning': 'Planejamento',
    'nav.settings': 'Configurações',

    // Dashboard & Metrics
    'dashboard.addColumn': 'Nova Coluna',
    'metrics.title': 'Métricas de {period}',
    'metrics.currentMonth': 'Mês Atual',
    'metrics.receivedIncome': 'Receitas Recebidas',
    'metrics.paidExpenses': 'Despesas Pagas',
    'metrics.actualBalance': 'Saldo Atual',
    'metrics.pendingExpenses': 'Despesas Pendentes',
    'metrics.expectedBalance': 'Saldo Previsto',
    'metrics.incomeSpent': 'Renda Gasta',

    // Columns / Body
    'column.allTransactions': 'Todas as transações',
    'column.paid': 'Pago',
    'column.pending': 'Pendente',
    'column.archived': 'Arquivado',
    'column.reconciled': 'Conciliado',
    'column.unreconciled': 'Não conciliado',
    'column.noTransactions': 'Sem transações.',
    'column.noFilteredTransactions': 'Nenhuma transação corresponde a este filtro.',
    'column.total': 'Total',
    'column.filteredTotal': 'Total filtrado',
    'common.edit': 'Editar',
    'common.archive': 'Arquivar',
    'common.restore': 'Restaurar',
    'common.cancel': 'Cancelar',
    'common.save': 'Salvar',
    'common.close': 'Fechar',
    'common.clear': 'Limpar',
    'common.from': 'De',
    'common.to': 'Até',

    // All Transactions
    'transactions.title': 'Todas as Transações',
    'transactions.importStatement': 'Importar Extrato',
    'transactions.newTransaction': 'Nova Transação',
    'transactions.search': 'Buscar transações',
    'transactions.category': 'Categoria',
    'transactions.subcategory': 'Subcategoria',
    'transactions.paymentMethod': 'Forma de Pagamento',
    'transactions.tag': 'Tag',
    'transactions.reconciliation': 'Conciliação',
    'transactions.status': 'Status',
    'transactions.minAmount': 'Valor mínimo',
    'transactions.maxAmount': 'Valor máximo',
    'transactions.perPage': 'Por página',
    'transactions.clearFilters': 'Limpar Filtros',
    'transactions.markPaid': 'Marcar Pago',
    'transactions.markPending': 'Marcar Pendente',
    'transactions.reconcile': 'Conciliar',
    'transactions.unreconcile': 'Desconciliar',
    'transactions.empty': 'Nenhuma transação corresponde aos filtros selecionados.',

    // Planning
    'planning.title': 'Planejamento',
    'planning.subtitle': 'Planeje limites por categoria, compras parceladas e transações recorrentes.',
    'planning.budgetsTab': 'Orçamentos Mensais',
    'planning.recurringTab': 'Transações Recorrentes',
    'planning.installmentsTab': 'Planos de Parcelamento',
    'planning.copyPreviousMonth': 'Copiar Mês Anterior',
    'planning.totalBudget': 'Orçamento Total',
    'planning.budgetedSpending': 'Gasto Orçado',
    'planning.remaining': 'Restante',
    'planning.editFuture': 'Editar Futuras ({count})',
    'planning.archiveRemaining': 'Arquivar Restantes ({count})',

    // Reports
    'reports.expensesTab': 'Despesas',
    'reports.incomeTab': 'Receitas',
    'reports.cashflowTab': 'Fluxo de Caixa',
    'reports.spendingOverview': 'Visão Geral de Gastos',
    'reports.incomeOverview': 'Visão Geral de Receitas',
    'reports.cashflowOverview': 'Fluxo de Caixa e Evolução Mensal',
    'reports.applyPeriod': 'Aplicar Período',
    'reports.months6': '6 Meses',
    'reports.months12': '12 Meses',
    'reports.totalExpenses': 'Total de Despesas',
    'reports.totalIncome': 'Total de Receitas',
    'reports.received': 'Recebido',
    'reports.savingsRate': 'Taxa de Poupança',

    // Settings
    'settings.columns': 'Colunas',
    'settings.subcategories': 'Subcategorias',
    'settings.paymentMethods': 'Formas de Pagamento',
    'settings.tags': 'Tags',
    'settings.currency': 'Moeda',
    'settings.language': 'Idioma e Região',
    'settings.notifications': 'Notificações',
    'settings.data': 'Dados e Backup',
    'settings.languageTitle': 'Idioma e Região',
    'settings.languageSubtitle': 'Escolha o idioma e a formatação regional de datas e valores monetários usados no Prisma.',
    'settings.languageLabel': 'Idioma e Formato de Data',
    'settings.languageHint': 'Altera os textos da interface, o formato de data (MM/DD/AAAA ou DD/MM/AAAA) e os separadores numéricos.',
    'settings.languageSaved': 'Idioma alterado para {name}.',
    'settings.languageSaveError': 'Não foi possível salvar a preferência de idioma.',
    'settings.languageLoadError': 'Não foi possível carregar a preferência de idioma.',
  },
};

export function t(key, params = {}) {
  const dictionary = messages[currentLocale.value] || messages[DEFAULT_LOCALE];
  const template = dictionary[key] ?? messages[DEFAULT_LOCALE][key] ?? key;
  return template.replace(/\{(\w+)\}/g, (_, name) => (
    Object.hasOwn(params, name) ? String(params[name]) : `{${name}}`
  ));
}
