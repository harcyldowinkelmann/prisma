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
    'nav.subtitle.dashboard': 'Your financial flow separated into clear, balanced columns',
    'nav.subtitle.metrics': 'Analyze expenses, income, and monthly cash-flow trends',
    'nav.subtitle.transactions': 'Search, filter, reconcile, and manage your complete history',
    'nav.subtitle.planning': 'Control monthly budgets, recurring rules, and installment plans',
    'nav.subtitle.settings': 'Customize columns, tags, currency, language, and backups',
    'brand.tagline': 'Personal Finance',
    'sidebar.monthBalance': 'Actual Balance',
    'sidebar.incomeUsed': 'Income spent',
    'sidebar.reserves': 'Reserves',
    'sidebar.runwayShort': '{months} mo runway',
    'sidebar.quickData': 'Data & Backup',
    'sidebar.exportCsv': 'Export CSV',
    'sidebar.saveBackup': 'Save Backup',
    'sidebar.restoreBackup': 'Restore Backup',

    // Dashboard & Metrics
    'dashboard.addColumn': 'Add Column',
    'dashboard.emptyColumns': 'No columns yet. Add your first income or expense column to begin.',
    'metrics.title': '{period} Metrics',
    'metrics.currentMonth': 'Current Month',
    'metrics.receivedIncome': 'Received Income',
    'metrics.receivedIncomeHint': 'Settled income in period',
    'metrics.paidExpenses': 'Paid Expenses',
    'metrics.paidExpensesHint': 'Settled outflows in period',
    'metrics.actualBalance': 'Actual Balance',
    'metrics.actualBalanceHint': 'Received minus paid',
    'metrics.actualBalanceAfterReserve': 'After {amount} moved to reserve',
    'metrics.pendingExpenses': 'Pending Expenses',
    'metrics.pendingExpensesHint': 'Scheduled or unpaid bills',
    'metrics.expectedBalance': 'Expected Balance',
    'metrics.expectedBalanceHint': 'Projected end-of-month net',
    'metrics.expectedCoveredByReserve': 'Covered by reserves',
    'metrics.incomeSpent': 'Income Spent',
    'metrics.incomeSpentHint': 'Share of received income',

    // Columns / Body
    'column.allTransactions': 'All transactions',
    'column.paid': 'Paid',
    'column.pending': 'Pending',
    'column.archived': 'Archived',
    'column.reconciled': 'Reconciled',
    'column.unreconciled': 'Unreconciled',
    'column.noTransactions': 'No transactions yet.',
    'column.noFilteredTransactions': 'No transactions match this filter.',
    'column.addEntry': 'Add transaction',
    'column.moveLeft': 'Move left',
    'column.moveRight': 'Move right',
    'column.editColumn': 'Edit column',
    'column.archiveColumn': 'Archive column',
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

    // Transaction save feedback
    'transaction.saved': 'Transaction saved.',
    'transaction.savedInPeriod': 'Transaction saved in {period}.',
    'transaction.savedInstallments': '{count} installments saved starting in {period}.',
    'transaction.updated': 'Transaction updated.',
    'transaction.updatedInPeriod': 'Transaction updated in {period}.',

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
    'planning.reservesTab': 'Reserves',
    'planning.copyPreviousMonth': 'Copy Previous Month',

    // Reserves / Emergency Fund
    'reserves.title': 'Emergency Fund & Reserves',
    'reserves.subtitle': 'Track your safety net separately from monthly expenses, transfer from incomes, or withdraw when needed.',
    'reserves.newReserve': 'New Reserve',
    'reserves.editReserve': 'Edit Reserve',
    'reserves.totalBalance': 'Total Reserves',
    'reserves.runway': 'Estimated Runway',
    'reserves.runwayMonths': '{months} months',
    'reserves.runwayHint': 'Based on {avg}/mo avg expenses',
    'reserves.runwayNoExpenses': 'Record paid expenses to estimate runway',
    'reserves.autoSweepTitle': 'Auto-transfer unspent balance',
    'reserves.autoSweepHint': 'Moves positive monthly surplus to default reserve (since {month})',
    'reserves.defaultBadge': 'Default',
    'reserves.targetProgress': 'Goal: {target}',
    'reserves.noTarget': 'No target set',
    'reserves.adjustBalance': 'Adjust Balance',
    'reserves.withdraw': 'Withdraw to Incomes',
    'reserves.historyTitle': 'Reserve Movement History',
    'reserves.historyEmpty': 'No reserve movements yet. Click "Adjust Balance" to set your starting Emergency Fund.',
    'reserves.adjustDialogTitle': 'Adjust {name}',
    'reserves.currentBalanceLabel': 'Current balance: {amount}',
    'reserves.newBalanceLabel': 'New Balance',
    'reserves.noteOptional': 'Note (optional)',
    'reserves.withdrawDialogTitle': 'Withdraw from {name}',
    'reserves.availableLabel': 'Available in reserve: {amount}',
    'reserves.withdrawAmountLabel': 'Amount to Withdraw',
    'reserves.destinationColumn': 'Destination Income Column',
    'reserves.initialBalanceLabel': 'Initial Balance',
    'reserves.targetOptional': 'Target Goal (optional)',
    'reserves.balanceUpdated': 'Reserve balance updated.',
    'reserves.withdrawSuccess': 'Withdrawal added to Incomes.',
    'reserves.reserveCreated': 'Reserve created.',
    'reserves.reserveUpdated': 'Reserve updated.',
    'reserves.reserveArchived': 'Reserve archived.',
    'reserves.transferToReserve': 'Transfer to Reserve',
    'reserves.transferTitle': 'Transfer Income to Reserve',
    'reserves.transferRemaining': 'Remaining from this income: {amount}',
    'reserves.transferSuccess': 'Transferred {amount} to {name}.',
    'reserves.fromReserveBadge': 'From {name}',
    'reserves.transferredTag': '{amount} → Reserve',
    'reserves.type.initial': 'Initial',
    'reserves.type.adjustment': 'Manual Adjust',
    'reserves.type.incomeTransfer': 'From Income',
    'reserves.type.withdrawal': 'Withdrawal',
    'reserves.type.withdrawalReversal': 'Withdrawal Reversed',
    'reserves.type.monthClose': 'Month Close',
    'reserves.type.monthCloseAdjustment': 'Retroactive Adjust',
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
    'nav.subtitle.dashboard': 'Seu fluxo financeiro dividido em colunas claras e organizadas',
    'nav.subtitle.metrics': 'Analise despesas, receitas e a evolução mensal do fluxo de caixa',
    'nav.subtitle.transactions': 'Busque, filtre, concilie e gerencie todo o histórico',
    'nav.subtitle.planning': 'Controle orçamentos mensais, recorrências e planos parcelados',
    'nav.subtitle.settings': 'Personalize colunas, tags, moeda, idioma e backups',
    'brand.tagline': 'Finanças Pessoais',
    'sidebar.monthBalance': 'Saldo Atual',
    'sidebar.incomeUsed': 'Renda gasta',
    'sidebar.reserves': 'Reservas',
    'sidebar.runwayShort': '{months} m de folga',
    'sidebar.quickData': 'Dados e Backup',
    'sidebar.exportCsv': 'Exportar CSV',
    'sidebar.saveBackup': 'Salvar Backup',
    'sidebar.restoreBackup': 'Restaurar Backup',

    // Dashboard & Metrics
    'dashboard.addColumn': 'Nova Coluna',
    'dashboard.emptyColumns': 'Nenhuma coluna ainda. Crie sua primeira coluna de receita ou despesa.',
    'metrics.title': 'Métricas de {period}',
    'metrics.currentMonth': 'Mês Atual',
    'metrics.receivedIncome': 'Receitas Recebidas',
    'metrics.receivedIncomeHint': 'Entradas confirmadas no mês',
    'metrics.paidExpenses': 'Despesas Pagas',
    'metrics.paidExpensesHint': 'Saídas quitadas no mês',
    'metrics.actualBalance': 'Saldo Atual',
    'metrics.actualBalanceHint': 'Receitas recebidas − pagas',
    'metrics.actualBalanceAfterReserve': 'Após {amount} enviados à reserva',
    'metrics.pendingExpenses': 'Despesas Pendentes',
    'metrics.pendingExpensesHint': 'Contas a vencer ou em aberto',
    'metrics.expectedBalance': 'Saldo Previsto',
    'metrics.expectedBalanceHint': 'Projeção ao fim do mês',
    'metrics.expectedCoveredByReserve': 'Coberto pelas reservas',
    'metrics.incomeSpent': 'Renda Gasta',
    'metrics.incomeSpentHint': 'Parcela da renda recebida',

    // Columns / Body
    'column.allTransactions': 'Todas as transações',
    'column.paid': 'Pago',
    'column.pending': 'Pendente',
    'column.archived': 'Arquivado',
    'column.reconciled': 'Conciliado',
    'column.unreconciled': 'Não conciliado',
    'column.noTransactions': 'Sem transações ainda.',
    'column.noFilteredTransactions': 'Nenhuma transação corresponde a este filtro.',
    'column.addEntry': 'Adicionar transação',
    'column.moveLeft': 'Mover à esquerda',
    'column.moveRight': 'Mover à direita',
    'column.editColumn': 'Editar coluna',
    'column.archiveColumn': 'Arquivar coluna',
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

    // Transaction save feedback
    'transaction.saved': 'Transação salva.',
    'transaction.savedInPeriod': 'Transação salva em {period}.',
    'transaction.savedInstallments': '{count} parcelas salvas a partir de {period}.',
    'transaction.updated': 'Transação atualizada.',
    'transaction.updatedInPeriod': 'Transação atualizada em {period}.',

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
    'planning.reservesTab': 'Reservas',
    'planning.copyPreviousMonth': 'Copiar Mês Anterior',

    // Reserves / Emergency Fund
    'reserves.title': 'Reserva de Emergência e Reservas',
    'reserves.subtitle': 'Acompanhe sua reserva fora dos gastos mensais, transfira sobras de receitas ou faça resgates quando precisar.',
    'reserves.newReserve': 'Nova Reserva',
    'reserves.editReserve': 'Editar Reserva',
    'reserves.totalBalance': 'Total em Reservas',
    'reserves.runway': 'Autonomia Estimada',
    'reserves.runwayMonths': '{months} meses',
    'reserves.runwayHint': 'Média de {avg}/mês em despesas',
    'reserves.runwayNoExpenses': 'Registre despesas pagas para calcular a autonomia',
    'reserves.autoSweepTitle': 'Transferir sobra ao fechar o mês',
    'reserves.autoSweepHint': 'Move sobras positivas para a reserva padrão (desde {month})',
    'reserves.defaultBadge': 'Padrão',
    'reserves.targetProgress': 'Meta: {target}',
    'reserves.noTarget': 'Sem meta definida',
    'reserves.adjustBalance': 'Ajustar Saldo',
    'reserves.withdraw': 'Retirar para Receitas',
    'reserves.historyTitle': 'Histórico de Movimentações',
    'reserves.historyEmpty': 'Nenhuma movimentação ainda. Clique em "Ajustar Saldo" para definir sua Reserva de Emergência.',
    'reserves.adjustDialogTitle': 'Ajustar {name}',
    'reserves.currentBalanceLabel': 'Saldo atual: {amount}',
    'reserves.newBalanceLabel': 'Novo Saldo',
    'reserves.noteOptional': 'Observação (opcional)',
    'reserves.withdrawDialogTitle': 'Retirar de {name}',
    'reserves.availableLabel': 'Disponível na reserva: {amount}',
    'reserves.withdrawAmountLabel': 'Valor a Retirar',
    'reserves.destinationColumn': 'Coluna de Receita de Destino',
    'reserves.initialBalanceLabel': 'Saldo Inicial',
    'reserves.targetOptional': 'Meta (opcional)',
    'reserves.balanceUpdated': 'Saldo da reserva atualizado.',
    'reserves.withdrawSuccess': 'Resgate lançado em Receitas.',
    'reserves.reserveCreated': 'Reserva criada.',
    'reserves.reserveUpdated': 'Reserva atualizada.',
    'reserves.reserveArchived': 'Reserva arquivada.',
    'reserves.transferToReserve': 'Transferir para Reserva',
    'reserves.transferTitle': 'Transferir Receita para Reserva',
    'reserves.transferRemaining': 'Restante desta receita: {amount}',
    'reserves.transferSuccess': 'Transferido {amount} para {name}.',
    'reserves.fromReserveBadge': 'Da {name}',
    'reserves.transferredTag': '{amount} → Reserva',
    'reserves.type.initial': 'Inicial',
    'reserves.type.adjustment': 'Ajuste Manual',
    'reserves.type.incomeTransfer': 'De Receita',
    'reserves.type.withdrawal': 'Resgate',
    'reserves.type.withdrawalReversal': 'Estorno Resgate',
    'reserves.type.monthClose': 'Fechamento Mês',
    'reserves.type.monthCloseAdjustment': 'Ajuste Retroativo',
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
