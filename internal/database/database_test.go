package database

import (
	"database/sql"
	"math"
	"path/filepath"
	"prisma/internal/models"
	"prisma/internal/statement"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

func newTestRepository(t *testing.T) *Repository {
	t.Helper()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "prisma-test.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})

	repo := &Repository{db: db}
	if err := repo.initTables(); err != nil {
		t.Fatalf("initialize test database: %v", err)
	}

	return repo
}

func saveTestTransaction(t *testing.T, repo *Repository, transaction models.Transaction) {
	t.Helper()
	if err := repo.SaveTransaction(transaction); err != nil {
		t.Fatalf("save transaction %q: %v", transaction.Description, err)
	}
}

func TestInitTablesMigratesLegacySchemaAndPreservesPreference(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy-prisma.db"))
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close legacy database: %v", err)
		}
	})

	_, err = db.Exec(`CREATE TABLE transactions (
		uuid TEXT PRIMARY KEY,
		description TEXT NOT NULL,
		amount REAL NOT NULL,
		date TEXT NOT NULL,
		category TEXT NOT NULL,
		active INTEGER NOT NULL DEFAULT 1
	);`)
	if err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	_, err = db.Exec(`
		INSERT INTO transactions (uuid, description, amount, date, category, active)
		VALUES (?, 'Exact decimal', 12.34, '2026-08-01', 'Fixed Expenses', 1),
		       (?, 'Single decimal', 0.1, '2026-08-02', 'Fixed Expenses', 1),
		       (?, 'Rounded legacy decimal', 19.995, '2026-08-03', 'Fixed Expenses', 1);
	`, uuid.New().String(), uuid.New().String(), uuid.New().String())
	if err != nil {
		t.Fatalf("insert legacy transactions: %v", err)
	}

	repo := &Repository{db: db}
	if err := repo.initTables(); err != nil {
		t.Fatalf("migrate legacy schema: %v", err)
	}
	if err := repo.initTables(); err != nil {
		t.Fatalf("repeat schema migration: %v", err)
	}

	columns := make(map[string]bool)
	rows, err := db.Query("PRAGMA table_info(transactions);")
	if err != nil {
		t.Fatalf("read migrated schema: %v", err)
	}
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue interface{}
			primaryKey   int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			t.Fatalf("scan migrated schema: %v", err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate migrated schema: %v", err)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close migrated schema query: %v", err)
	}

	for _, migration := range transactionColumnMigrations {
		if !columns[migration.name] {
			t.Errorf("expected migrated column %q", migration.name)
		}
	}
	if !columns["amount_cents"] {
		t.Fatal("expected integer amount_cents column after migration")
	}
	if columns["amount"] {
		t.Fatal("expected legacy floating-point amount column to be removed")
	}

	wantCents := map[string]int64{
		"Exact decimal":          1234,
		"Single decimal":         10,
		"Rounded legacy decimal": 2000,
	}
	amountRows, err := db.Query("SELECT description, amount_cents FROM transactions;")
	if err != nil {
		t.Fatalf("read migrated transaction amounts: %v", err)
	}
	for amountRows.Next() {
		var description string
		var amountCents int64
		if err := amountRows.Scan(&description, &amountCents); err != nil {
			amountRows.Close()
			t.Fatalf("scan migrated transaction amount: %v", err)
		}
		if amountCents != wantCents[description] {
			t.Errorf("%s: expected %d cents, got %d", description, wantCents[description], amountCents)
		}
		delete(wantCents, description)
	}
	if err := amountRows.Err(); err != nil {
		amountRows.Close()
		t.Fatalf("iterate migrated transaction amounts: %v", err)
	}
	if err := amountRows.Close(); err != nil {
		t.Fatalf("close migrated transaction amounts: %v", err)
	}
	if len(wantCents) != 0 {
		t.Fatalf("missing migrated transaction amounts: %#v", wantCents)
	}
	var nonIntegerAmounts int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM transactions WHERE typeof(amount_cents) != 'integer';",
	).Scan(&nonIntegerAmounts); err != nil {
		t.Fatalf("verify migrated amount storage type: %v", err)
	}
	if nonIntegerAmounts != 0 {
		t.Fatalf("expected every migrated amount to use SQLite integer storage, found %d invalid values", nonIntegerAmounts)
	}

	enabled, err := repo.GetNotificationsEnabled()
	if err != nil {
		t.Fatalf("read default notification preference: %v", err)
	}
	if !enabled {
		t.Fatal("expected notifications to be enabled by default")
	}

	if err := repo.SetNotificationsEnabled(false); err != nil {
		t.Fatalf("disable notifications: %v", err)
	}
	if err := repo.initTables(); err != nil {
		t.Fatalf("repeat migration after preference update: %v", err)
	}

	enabled, err = repo.GetNotificationsEnabled()
	if err != nil {
		t.Fatalf("read persisted notification preference: %v", err)
	}
	if enabled {
		t.Fatal("expected schema initialization to preserve the disabled preference")
	}
}

func TestGetPendingNotificationsFiltersIneligibleTransactions(t *testing.T) {
	repo := newTestRepository(t)
	const today = "2026-08-26"

	eligible := []models.Transaction{
		{UUID: uuid.New(), Description: "Due today", AmountCents: 10000, Date: today, Category: "Fixed Expenses", Active: true},
		{UUID: uuid.New(), Description: "Overdue", AmountCents: 20000, Date: "2026-08-25", Category: "Variable Expenses", Active: true},
		{UUID: uuid.New(), Description: "Notified yesterday", AmountCents: 30000, Date: "2026-08-24", Category: "Fixed Expenses", Active: true},
	}
	for _, transaction := range eligible {
		saveTestTransaction(t, repo, transaction)
	}
	if err := repo.MarkAsNotified(eligible[2].UUID.String(), "2026-08-25"); err != nil {
		t.Fatalf("mark transaction as notified yesterday: %v", err)
	}

	ineligible := []models.Transaction{
		{UUID: uuid.New(), Description: "Future expense", AmountCents: 1000, Date: "2026-08-27", Category: "Fixed Expenses", Active: true},
		{UUID: uuid.New(), Description: "Paid expense", AmountCents: 2000, Date: today, Category: "Fixed Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Pending income", AmountCents: 3000, Date: today, Category: "Incomes", Active: true},
		{UUID: uuid.New(), Description: "Archived expense", AmountCents: 4000, Date: today, Category: "Fixed Expenses", Active: false},
		{UUID: uuid.New(), Description: "Already notified", AmountCents: 5000, Date: today, Category: "Fixed Expenses", Active: true},
	}
	for _, transaction := range ineligible {
		saveTestTransaction(t, repo, transaction)
	}
	if err := repo.MarkAsNotified(ineligible[4].UUID.String(), today); err != nil {
		t.Fatalf("mark transaction as notified today: %v", err)
	}

	if err := repo.AddCategory("Inactive Expenses", -1); err != nil {
		t.Fatalf("add inactive expense category: %v", err)
	}
	categories, err := repo.GetCategories()
	if err != nil {
		t.Fatalf("get categories: %v", err)
	}
	for _, category := range categories {
		if category.Name == "Inactive Expenses" {
			if err := repo.SoftDeleteCategory(category.UUID); err != nil {
				t.Fatalf("inactivate expense category: %v", err)
			}
		}
	}
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Inactive category", AmountCents: 6000,
		Date: today, Category: "Inactive Expenses", Active: true,
	})

	pending, err := repo.GetPendingNotifications(today)
	if err != nil {
		t.Fatalf("get pending notifications: %v", err)
	}

	want := map[string]bool{
		"Due today":          true,
		"Overdue":            true,
		"Notified yesterday": true,
	}
	if len(pending) != len(want) {
		t.Fatalf("expected %d pending expenses, got %d: %#v", len(want), len(pending), pending)
	}
	for _, transaction := range pending {
		if !want[transaction.Description] {
			t.Errorf("unexpected pending transaction %q", transaction.Description)
		}
	}
}

func TestMarkAsNotifiedRejectsUnknownTransaction(t *testing.T) {
	repo := newTestRepository(t)
	if err := repo.MarkAsNotified(uuid.New().String(), "2026-08-26"); err == nil {
		t.Fatal("expected an error for an unknown transaction")
	}
}

func TestGetNotificationsEnabledRejectsInvalidStoredValue(t *testing.T) {
	repo := newTestRepository(t)
	_, err := repo.db.Exec(
		"UPDATE app_settings SET value = ? WHERE key = ?;",
		"invalid",
		notificationsEnabledSettingKey,
	)
	if err != nil {
		t.Fatalf("store invalid notification preference: %v", err)
	}

	if _, err := repo.GetNotificationsEnabled(); err == nil {
		t.Fatal("expected an error for an invalid notification preference")
	}
}

func TestGetFinancialMetricsCalculatesSelectedPeriod(t *testing.T) {
	repo := newTestRepository(t)
	if err := repo.AddCategory("Subscriptions", -1); err != nil {
		t.Fatalf("add custom expense category: %v", err)
	}

	transactions := []models.Transaction{
		{UUID: uuid.New(), Description: "Received salary", AmountCents: 300000, Date: "2026-08-05", Category: "Incomes", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Expected bonus", AmountCents: 50000, Date: "2026-08-20", Category: "Incomes", IsPaid: false, Active: true},
		{UUID: uuid.New(), Description: "Paid rent", AmountCents: 120000, Date: "2026-08-10", Category: "Fixed Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Pending electricity", AmountCents: 30000, Date: "2026-08-25", Category: "Fixed Expenses", IsPaid: false, Active: true},
		{UUID: uuid.New(), Description: "Paid groceries", AmountCents: 20000, Date: "2026-08-11", Category: "Variable Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Pending subscription", AmountCents: 10000, Date: "2026-08-12", Category: "Subscriptions", IsPaid: false, Active: true},
		{UUID: uuid.New(), Description: "Archived expense", AmountCents: 99900, Date: "2026-08-15", Category: "Variable Expenses", IsPaid: true, Active: false},
		{UUID: uuid.New(), Description: "Previous month expense", AmountCents: 80000, Date: "2026-07-31", Category: "Fixed Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Next month income", AmountCents: 90000, Date: "2026-09-01", Category: "Incomes", IsPaid: true, Active: true},
	}
	for _, transaction := range transactions {
		saveTestTransaction(t, repo, transaction)
	}

	metrics, err := repo.GetFinancialMetrics("2026-08-01", "2026-08-31")
	if err != nil {
		t.Fatalf("get financial metrics: %v", err)
	}

	assertInt64Equal(t, "received income", metrics.ReceivedIncomeCents, 300000)
	assertInt64Equal(t, "paid expenses", metrics.PaidExpensesCents, 140000)
	assertInt64Equal(t, "pending expenses", metrics.PendingExpensesCents, 40000)
	assertInt64Equal(t, "actual balance", metrics.ActualBalanceCents, 160000)
	assertInt64Equal(t, "expected balance", metrics.ExpectedBalanceCents, 170000)
	assertFloatEqual(t, "income spent percentage", metrics.IncomeSpentPercentage, 46.6666666667)
	if !metrics.HasReceivedIncome {
		t.Fatal("expected received income flag to be true")
	}

	wantCategories := map[string]models.CategoryMetric{
		"Incomes":           {TotalAmountCents: 350000, PaidAmountCents: 300000, PendingAmountCents: 50000},
		"Fixed Expenses":    {TotalAmountCents: 150000, PaidAmountCents: 120000, PendingAmountCents: 30000},
		"Variable Expenses": {TotalAmountCents: 20000, PaidAmountCents: 20000, PendingAmountCents: 0},
		"Subscriptions":     {TotalAmountCents: 10000, PaidAmountCents: 0, PendingAmountCents: 10000},
	}
	if len(metrics.Categories) != len(wantCategories) {
		t.Fatalf("expected %d category metrics, got %d", len(wantCategories), len(metrics.Categories))
	}
	for _, category := range metrics.Categories {
		want, ok := wantCategories[category.Name]
		if !ok {
			t.Errorf("unexpected category metric %q", category.Name)
			continue
		}
		assertInt64Equal(t, category.Name+" total", category.TotalAmountCents, want.TotalAmountCents)
		assertInt64Equal(t, category.Name+" paid", category.PaidAmountCents, want.PaidAmountCents)
		assertInt64Equal(t, category.Name+" pending", category.PendingAmountCents, want.PendingAmountCents)
	}
}

func TestGetFinancialMetricsHandlesNoReceivedIncome(t *testing.T) {
	repo := newTestRepository(t)
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Pending expense", AmountCents: 5000,
		Date: "2026-08-10", Category: "Fixed Expenses", Active: true,
	})

	metrics, err := repo.GetFinancialMetrics("2026-08-01", "2026-08-31")
	if err != nil {
		t.Fatalf("get financial metrics without income: %v", err)
	}
	if metrics.HasReceivedIncome {
		t.Fatal("expected received income flag to be false")
	}
	assertFloatEqual(t, "income spent percentage", metrics.IncomeSpentPercentage, 0)
	assertInt64Equal(t, "expected balance", metrics.ExpectedBalanceCents, -5000)
}

func TestGetFinancialMetricsAddsCentsExactly(t *testing.T) {
	repo := newTestRepository(t)
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Ten cents", AmountCents: 10,
		Date: "2026-08-10", Category: "Incomes", IsPaid: true, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Twenty cents", AmountCents: 20,
		Date: "2026-08-11", Category: "Incomes", IsPaid: true, Active: true,
	})

	metrics, err := repo.GetFinancialMetrics("2026-08-01", "2026-08-31")
	if err != nil {
		t.Fatalf("get exact cent metrics: %v", err)
	}
	assertInt64Equal(t, "exact received income", metrics.ReceivedIncomeCents, 30)
	assertInt64Equal(t, "exact actual balance", metrics.ActualBalanceCents, 30)
}

func TestGetFinancialMetricsValidatesDateRange(t *testing.T) {
	repo := newTestRepository(t)
	testCases := []struct {
		name      string
		startDate string
		endDate   string
	}{
		{name: "invalid start", startDate: "08/01/2026", endDate: "2026-08-31"},
		{name: "invalid end", startDate: "2026-08-01", endDate: "August 31"},
		{name: "reversed range", startDate: "2026-08-31", endDate: "2026-08-01"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := repo.GetFinancialMetrics(testCase.startDate, testCase.endDate); err == nil {
				t.Fatal("expected an invalid date range error")
			}
		})
	}
}

func TestGetSpendingReportGroupsExpensesAcrossAllDimensions(t *testing.T) {
	repo := newTestRepository(t)

	transactions := []models.Transaction{
		{
			UUID: uuid.New(), Description: "Paid rent", AmountCents: 10000,
			Date: "2026-08-01", Category: "Fixed Expenses", Subcategory: "Housing",
			PaymentMethod: "Bank Transfer", Tags: "Home, Essential", IsPaid: true, Active: true,
		},
		{
			UUID: uuid.New(), Description: "Pending groceries", AmountCents: 5000,
			Date: "2026-08-31", Category: "Variable Expenses", Subcategory: "Food",
			PaymentMethod: "Credit Card", Tags: "Food, essential, FOOD", IsPaid: false, Active: true,
		},
		{
			UUID: uuid.New(), Description: "Expense without details", AmountCents: 2500,
			Date: "2026-08-15", Category: "Variable Expenses", IsPaid: true, Active: true,
		},
		{UUID: uuid.New(), Description: "Income", AmountCents: 99999, Date: "2026-08-10", Category: "Incomes", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Archived", AmountCents: 88888, Date: "2026-08-10", Category: "Fixed Expenses", IsPaid: true, Active: false},
		{UUID: uuid.New(), Description: "Outside period", AmountCents: 77777, Date: "2026-09-01", Category: "Fixed Expenses", IsPaid: true, Active: true},
	}
	for _, transaction := range transactions {
		saveTestTransaction(t, repo, transaction)
	}

	categories, err := repo.GetCategories()
	if err != nil {
		t.Fatalf("get categories: %v", err)
	}
	for _, category := range categories {
		if category.Name == "Fixed Expenses" {
			if err := repo.SoftDeleteCategory(category.UUID); err != nil {
				t.Fatalf("inactivate historical category: %v", err)
			}
		}
	}

	report, err := repo.GetSpendingReport("2026-08-01", "2026-08-31")
	if err != nil {
		t.Fatalf("get spending report: %v", err)
	}

	assertInt64Equal(t, "total expenses", report.TotalExpensesCents, 17500)
	assertInt64Equal(t, "paid expenses", report.PaidExpensesCents, 12500)
	assertInt64Equal(t, "pending expenses", report.PendingExpensesCents, 5000)
	if report.TransactionCount != 3 {
		t.Fatalf("expected 3 report transactions, got %d", report.TransactionCount)
	}

	assertReportGroup(t, report.ByCategory, "Fixed Expenses", 10000, 10000, 0, 1, 57.1428571429)
	assertReportGroup(t, report.ByCategory, "Variable Expenses", 7500, 2500, 5000, 2, 42.8571428571)
	assertReportGroup(t, report.BySubcategory, "Housing", 10000, 10000, 0, 1, 57.1428571429)
	assertReportGroup(t, report.BySubcategory, "Food", 5000, 0, 5000, 1, 28.5714285714)
	assertReportGroup(t, report.BySubcategory, "Unspecified", 2500, 2500, 0, 1, 14.2857142857)
	assertReportGroup(t, report.ByPaymentMethod, "Bank Transfer", 10000, 10000, 0, 1, 57.1428571429)
	assertReportGroup(t, report.ByPaymentMethod, "Credit Card", 5000, 0, 5000, 1, 28.5714285714)
	assertReportGroup(t, report.ByPaymentMethod, "Unspecified", 2500, 2500, 0, 1, 14.2857142857)
	assertReportGroup(t, report.ByTag, "Essential", 15000, 10000, 5000, 2, 85.7142857143)
	assertReportGroup(t, report.ByTag, "Home", 10000, 10000, 0, 1, 57.1428571429)
	assertReportGroup(t, report.ByTag, "Food", 5000, 0, 5000, 1, 28.5714285714)
	assertReportGroup(t, report.ByTag, "Untagged", 2500, 2500, 0, 1, 14.2857142857)

	if report.ByCategory[0].Name != "Fixed Expenses" {
		t.Fatalf("expected report groups to be sorted by total, got %#v", report.ByCategory)
	}
}

func TestGetSpendingReportReturnsEmptyGroupsAndValidatesDateRange(t *testing.T) {
	repo := newTestRepository(t)

	report, err := repo.GetSpendingReport("2026-08-01", "2026-08-31")
	if err != nil {
		t.Fatalf("get empty spending report: %v", err)
	}
	if report.ByCategory == nil || report.BySubcategory == nil || report.ByPaymentMethod == nil || report.ByTag == nil {
		t.Fatal("expected empty report dimensions to be encoded as arrays")
	}

	testCases := []struct {
		name      string
		startDate string
		endDate   string
	}{
		{name: "invalid start", startDate: "08/01/2026", endDate: "2026-08-31"},
		{name: "invalid end", startDate: "2026-08-01", endDate: "August 31"},
		{name: "reversed range", startDate: "2026-08-31", endDate: "2026-08-01"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := repo.GetSpendingReport(testCase.startDate, testCase.endDate); err == nil {
				t.Fatal("expected an invalid date range error")
			}
		})
	}
}

func TestGetSpendingReportRejectsUnsafeAggregate(t *testing.T) {
	repo := newTestRepository(t)
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Maximum exact amount", AmountCents: models.MaxSafeAmountCents,
		Date: "2026-08-01", Category: "Fixed Expenses", IsPaid: true, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Overflowing cent", AmountCents: 1,
		Date: "2026-08-02", Category: "Fixed Expenses", IsPaid: true, Active: true,
	})

	if _, err := repo.GetSpendingReport("2026-08-01", "2026-08-31"); err == nil {
		t.Fatal("expected an unsafe aggregate error")
	}
}

func TestCurrencySettingPersistsAndRejectsUnsupportedCodes(t *testing.T) {
	repo := newTestRepository(t)

	currencyCode, err := repo.GetCurrencyCode()
	if err != nil {
		t.Fatalf("get default currency: %v", err)
	}
	if currencyCode != "USD" {
		t.Fatalf("expected default currency USD, got %s", currencyCode)
	}

	if err := repo.SetCurrencyCode(" brl "); err != nil {
		t.Fatalf("set supported currency: %v", err)
	}
	if err := repo.initTables(); err != nil {
		t.Fatalf("repeat schema initialization: %v", err)
	}
	currencyCode, err = repo.GetCurrencyCode()
	if err != nil {
		t.Fatalf("get persisted currency: %v", err)
	}
	if currencyCode != "BRL" {
		t.Fatalf("expected persisted currency BRL, got %s", currencyCode)
	}

	if err := repo.SetCurrencyCode("XYZ"); err == nil {
		t.Fatal("expected unsupported currency to be rejected")
	}
}

func TestGetTransactionsSupportsArchiveStatusAndDateFilters(t *testing.T) {
	repo := newTestRepository(t)
	transactions := []models.Transaction{
		{UUID: uuid.New(), Description: "Paid August expense", AmountCents: 10000, Date: "2026-08-10", Category: "Fixed Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Pending August expense", AmountCents: 20000, Date: "2026-08-20", Category: "Fixed Expenses", IsPaid: false, Active: true},
		{UUID: uuid.New(), Description: "September expense", AmountCents: 30000, Date: "2026-09-05", Category: "Variable Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Archived August expense", AmountCents: 40000, Date: "2026-08-15", Category: "Fixed Expenses", IsPaid: true, Active: false},
	}
	for _, transaction := range transactions {
		saveTestTransaction(t, repo, transaction)
	}

	activeTransactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil {
		t.Fatalf("get active transactions: %v", err)
	}
	if len(activeTransactions) != 3 {
		t.Fatalf("expected 3 active transactions, got %d", len(activeTransactions))
	}

	allTransactions, err := repo.GetTransactions(models.TransactionFilters{IncludeArchived: true})
	if err != nil {
		t.Fatalf("get transactions including archived: %v", err)
	}
	if len(allTransactions) != 4 {
		t.Fatalf("expected 4 transactions including archived, got %d", len(allTransactions))
	}

	category := "Fixed Expenses"
	startDate := "2026-08-01"
	endDate := "2026-08-31"
	isPaid := true
	filtered, err := repo.GetTransactions(models.TransactionFilters{
		Category:        &category,
		StartDate:       &startDate,
		EndDate:         &endDate,
		IsPaid:          &isPaid,
		IncludeArchived: true,
	})
	if err != nil {
		t.Fatalf("get filtered transactions: %v", err)
	}
	if len(filtered) != 2 {
		t.Fatalf("expected 2 paid August fixed expenses including archived, got %d", len(filtered))
	}

	amountCents := int64(10000)
	amountFiltered, err := repo.GetTransactions(models.TransactionFilters{
		AmountCents:     &amountCents,
		IncludeArchived: true,
	})
	if err != nil {
		t.Fatalf("get transactions filtered by exact cents: %v", err)
	}
	if len(amountFiltered) != 1 || amountFiltered[0].Description != "Paid August expense" {
		t.Fatalf("unexpected exact cent filter results: %#v", amountFiltered)
	}
}

func TestStatementImportReconcilesMatchesImportsRowsAndPreventsDuplicates(t *testing.T) {
	repo := newTestRepository(t)
	existingID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: existingID, Description: "Recorded rent", AmountCents: 10000,
		Date: "2026-08-27", Category: "Fixed Expenses", IsPaid: false, Active: true,
	})

	entries := []models.StatementEntry{
		{
			RowNumber: 2, Date: "2026-08-27", Description: "BANK RENT", AmountCents: 10000,
			Type: -1, Occurrence: 1,
		},
		{
			RowNumber: 3, Date: "2026-08-28", Description: "SALARY", AmountCents: 250000,
			Type: 1, Occurrence: 1,
		},
	}
	for index := range entries {
		entries[index].Fingerprint = statement.Fingerprint(
			entries[index].Date,
			entries[index].Description,
			entries[index].Type,
			entries[index].AmountCents,
			entries[index].Occurrence,
		)
	}

	preview, err := repo.PrepareStatementPreview(entries)
	if err != nil {
		t.Fatalf("prepare statement preview: %v", err)
	}
	if preview.Rows[0].Action != "reconcile" || preview.Rows[0].MatchedTransactionID != existingID.String() {
		t.Fatalf("expected unique existing match, got %#v", preview.Rows[0])
	}
	if preview.Rows[1].Action != "import" {
		t.Fatalf("expected unmatched statement row to be imported, got %#v", preview.Rows[1])
	}

	result, err := repo.ImportStatementRows(preview.Rows, models.StatementImportOptions{
		IncomeCategory: "Incomes", ExpenseCategory: "Variable Expenses",
		Subcategory: "Imported", PaymentMethod: "Bank Statement", Tags: "statement",
	})
	if err != nil {
		t.Fatalf("import statement rows: %v", err)
	}
	if result.ReconciledCount != 1 || result.ImportedCount != 1 || result.SkippedCount != 0 {
		t.Fatalf("unexpected import result: %#v", result)
	}

	existing, err := repo.GetTransactionByID(existingID.String())
	if err != nil {
		t.Fatalf("get reconciled transaction: %v", err)
	}
	if !existing.Reconciled || !existing.IsPaid {
		t.Fatal("expected the matched transaction to be reconciled and marked as paid")
	}
	all, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil {
		t.Fatalf("get transactions after import: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected existing and imported transactions, got %d", len(all))
	}
	var imported models.Transaction
	for _, transaction := range all {
		if transaction.UUID != existingID {
			imported = transaction
		}
	}
	if imported.Description != "SALARY" || imported.Category != "Incomes" || !imported.IsPaid || !imported.Reconciled {
		t.Fatalf("unexpected imported transaction: %#v", imported)
	}
	existing.Description = "Rent with an updated description"
	if err := repo.UpdateTransaction(existing); err != nil {
		t.Fatalf("edit reconciled transaction description: %v", err)
	}
	existing, err = repo.GetTransactionByID(existingID.String())
	if err != nil || !existing.Reconciled {
		t.Fatalf("expected transaction to stay reconciled after editing: %#v, %v", existing, err)
	}

	duplicatePreview, err := repo.PrepareStatementPreview(entries)
	if err != nil {
		t.Fatalf("prepare duplicate preview: %v", err)
	}
	for _, row := range duplicatePreview.Rows {
		if !row.Duplicate || row.Action != "skip" {
			t.Fatalf("expected previously processed row to be skipped: %#v", row)
		}
	}
	duplicateResult, err := repo.ImportStatementRows(duplicatePreview.Rows, models.StatementImportOptions{})
	if err != nil {
		t.Fatalf("repeat statement import: %v", err)
	}
	if duplicateResult.SkippedCount != 2 || duplicateResult.ImportedCount != 0 || duplicateResult.ReconciledCount != 0 {
		t.Fatalf("unexpected duplicate import result: %#v", duplicateResult)
	}
}

func TestStatementRowsCannotReconcileTheSameTransaction(t *testing.T) {
	repo := newTestRepository(t)
	existingID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: existingID, Description: "Recorded payment", AmountCents: 1000,
		Date: "2026-08-27", Category: "Fixed Expenses", Active: true,
	})
	parsed, err := statement.Parse(
		"Date;Description;Amount\n2026-08-27;BANK PAYMENT;-10\n2026-08-27;BANK PAYMENT;-10\n",
		models.StatementParseOptions{
			Delimiter: "semicolon", HasHeader: true, DateColumn: 0, DescriptionColumn: 1,
			AmountMode: "signed", AmountColumn: 2, DateFormat: "yyyy-mm-dd", DecimalSeparator: "comma",
		},
	)
	if err != nil || len(parsed.Rows) != 2 || len(parsed.Errors) != 0 {
		t.Fatalf("parse repeated payments: %#v, %v", parsed, err)
	}
	preview, err := repo.PrepareStatementPreview(parsed.Rows)
	if err != nil {
		t.Fatalf("prepare repeated payments: %v", err)
	}
	first, second := preview.Rows[0], preview.Rows[1]
	if first.Action != "reconcile" || first.MatchedTransactionID != existingID.String() ||
		second.Action != "skip" || second.MatchedTransactionID != existingID.String() || second.Duplicate {
		t.Fatalf("expected one reconciliation suggestion and one conflicting match: %#v", preview.Rows)
	}

	second.Action = "reconcile"
	if _, err := repo.ImportStatementRows([]models.StatementEntry{first, second}, models.StatementImportOptions{}); err == nil ||
		!strings.Contains(err.Error(), "statement rows 2 and 3 cannot reconcile the same transaction") {
		t.Fatalf("expected error identifying both conflicting rows, got %v", err)
	}
	stored, err := repo.GetTransactionByID(existingID.String())
	if err != nil || stored.Reconciled || stored.IsPaid {
		t.Fatalf("expected rejected import to leave the transaction unchanged: %#v, %v", stored, err)
	}
	result, err := repo.ImportStatementRows(preview.Rows, models.StatementImportOptions{})
	if err != nil || result.ReconciledCount != 1 || result.ImportedCount != 0 || result.SkippedCount != 1 {
		t.Fatalf("expected the default actions to reconcile once and skip the conflict: %#v, %v", result, err)
	}

	// An identical payment can still be explicitly imported as a separate transaction.
	preview.Rows[1].Action = "import"
	result, err = repo.ImportStatementRows(preview.Rows, models.StatementImportOptions{ExpenseCategory: "Fixed Expenses"})
	if err != nil || result.ReconciledCount != 0 || result.ImportedCount != 1 || result.SkippedCount != 1 {
		t.Fatalf("expected one explicit import and the processed row skipped: %#v, %v", result, err)
	}
	result, err = repo.ImportStatementRows(preview.Rows, models.StatementImportOptions{ExpenseCategory: "Fixed Expenses"})
	if err != nil || result.SkippedCount != 2 || result.ReconciledCount != 0 || result.ImportedCount != 0 {
		t.Fatalf("expected both processed rows to be skipped on retry: %#v, %v", result, err)
	}
}

func TestStatementImportUsesTheChosenAmbiguousMatch(t *testing.T) {
	repo := newTestRepository(t)
	var candidateIDs []uuid.UUID
	for _, description := range []string{"Card payment A", "Card payment B", "Card payment C"} {
		id := uuid.New()
		candidateIDs = append(candidateIDs, id)
		saveTestTransaction(t, repo, models.Transaction{
			UUID: id, Description: description, AmountCents: 1000,
			Date: "2026-08-27", Category: "Fixed Expenses", Subcategory: "Bills", PaymentMethod: "Card", Active: true,
		})
	}
	wrongTypeID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: wrongTypeID, Description: "Income of the same amount", AmountCents: 1000,
		Date: "2026-08-27", Category: "Incomes", Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Archived expense", AmountCents: 1000,
		Date: "2026-08-27", Category: "Fixed Expenses", Active: false,
	})

	entry := models.StatementEntry{
		RowNumber: 2, Date: "2026-08-27", Description: "BANK PAYMENT",
		AmountCents: 1000, Type: -1, Occurrence: 1,
	}
	entry.Fingerprint = statement.Fingerprint(entry.Date, entry.Description, entry.Type, entry.AmountCents, entry.Occurrence)
	preview, err := repo.PrepareStatementPreview([]models.StatementEntry{entry})
	if err != nil {
		t.Fatalf("prepare ambiguous match: %v", err)
	}
	row := preview.Rows[0]
	if row.Action != "skip" || row.MatchedTransactionID != "" || len(row.Candidates) != len(candidateIDs) {
		t.Fatalf("expected the complete candidate list without a preselected match: %#v", row)
	}
	for index, candidate := range row.Candidates {
		if candidate.TransactionID != candidateIDs[index].String() || candidate.Category != "Fixed Expenses" ||
			candidate.Subcategory != "Bills" || candidate.PaymentMethod != "Card" {
			t.Fatalf("unexpected match candidate: %#v", candidate)
		}
	}

	row.Action = "reconcile"
	row.MatchedTransactionID = wrongTypeID.String()
	if _, err := repo.ImportStatementRows([]models.StatementEntry{row}, models.StatementImportOptions{}); err == nil {
		t.Fatal("expected confirmation to reject an ineligible transaction ID")
	}
	row.MatchedTransactionID = candidateIDs[2].String()
	row.Category = "Ignored when reconciling"
	row.Candidates = nil // Confirmation uses the selected ID and the current database state.
	result, err := repo.ImportStatementRows([]models.StatementEntry{row}, models.StatementImportOptions{})
	if err != nil || result.ReconciledCount != 1 || result.ImportedCount != 0 {
		t.Fatalf("expected the chosen match to be reconciled: %#v, %v", result, err)
	}
	for index, id := range candidateIDs {
		stored, err := repo.GetTransactionByID(id.String())
		if err != nil || stored.Reconciled != (index == 2) || stored.IsPaid != (index == 2) || stored.Category != "Fixed Expenses" {
			t.Fatalf("unexpected state after manual reconciliation: %#v, %v", stored, err)
		}
	}
}

func TestStatementImportUsesRowCategoriesAndValidatesThemAtomically(t *testing.T) {
	repo := newTestRepository(t)
	if err := repo.AddCategory("Archived income", 1); err != nil {
		t.Fatalf("add test category: %v", err)
	}
	var archivedID string
	if err := repo.db.QueryRow("SELECT uuid FROM categories WHERE name = ?;", "Archived income").Scan(&archivedID); err != nil {
		t.Fatalf("read test category: %v", err)
	}
	if err := repo.SoftDeleteCategory(archivedID); err != nil {
		t.Fatalf("archive test category: %v", err)
	}
	entries := []models.StatementEntry{
		{RowNumber: 2, Date: "2026-08-27", Description: "Coffee", AmountCents: 500, Type: -1, Category: "Variable Expenses"},
		{RowNumber: 3, Date: "2026-08-27", Description: "Rent", AmountCents: 90000, Type: -1},
		{RowNumber: 4, Date: "2026-08-27", Description: "Salary", AmountCents: 180000, Type: 1},
	}
	for index := range entries {
		entry := &entries[index]
		entry.Action = "import"
		entry.Occurrence = 1
		entry.Fingerprint = statement.Fingerprint(entry.Date, entry.Description, entry.Type, entry.AmountCents, entry.Occurrence)
	}
	options := models.StatementImportOptions{ExpenseCategory: "Fixed Expenses"}
	for _, invalidCategory := range []string{"", "Variable Expenses", "Archived income", "Unknown"} {
		entries[2].Category = invalidCategory
		if _, err := repo.ImportStatementRows(entries, options); err == nil || !strings.Contains(err.Error(), "statement row 4") {
			t.Fatalf("expected invalid category %q on row 4 to be rejected, got %v", invalidCategory, err)
		}
		transactions, err := repo.GetTransactions(models.TransactionFilters{})
		if err != nil || len(transactions) != 0 {
			t.Fatalf("expected invalid category to roll back all rows: %#v, %v", transactions, err)
		}
	}
	entries[2].Category = "Incomes"
	result, err := repo.ImportStatementRows(entries, options)
	if err != nil || result.ImportedCount != len(entries) {
		t.Fatalf("expected imports to use row-specific categories or the batch default: %#v, %v", result, err)
	}
	wantCategories := map[string]string{"Coffee": "Variable Expenses", "Rent": "Fixed Expenses", "Salary": "Incomes"}
	transactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil || len(transactions) != len(wantCategories) {
		t.Fatalf("unexpected imported transactions: %#v, %v", transactions, err)
	}
	for _, stored := range transactions {
		if stored.Category != wantCategories[stored.Description] {
			t.Fatalf("unexpected imported category: %#v", stored)
		}
	}
	result, err = repo.ImportStatementRows(entries, models.StatementImportOptions{})
	if err != nil || result.SkippedCount != len(entries) {
		t.Fatalf("expected retries to skip imported rows without requiring their old categories: %#v, %v", result, err)
	}
}

func TestReconciliationStateCanBeFilteredAndRequiresActiveTransaction(t *testing.T) {
	repo := newTestRepository(t)
	activeID := uuid.New()
	archivedID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: activeID, Description: "Active expense", AmountCents: 1000,
		Date: "2026-08-27", Category: "Fixed Expenses", Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: archivedID, Description: "Archived expense", AmountCents: 2000,
		Date: "2026-08-27", Category: "Fixed Expenses", Active: false,
	})

	if err := repo.SetTransactionReconciled(activeID.String(), true); err != nil {
		t.Fatalf("reconcile active transaction: %v", err)
	}
	if err := repo.SetTransactionReconciled(archivedID.String(), true); err == nil {
		t.Fatal("expected archived transaction reconciliation to fail")
	}
	reconciled := true
	filtered, err := repo.GetTransactions(models.TransactionFilters{Reconciled: &reconciled})
	if err != nil {
		t.Fatalf("filter reconciled transactions: %v", err)
	}
	if len(filtered) != 1 || filtered[0].UUID != activeID {
		t.Fatalf("unexpected reconciled filter result: %#v", filtered)
	}
	entry := models.StatementEntry{
		RowNumber: 2, Date: "2026-08-27", Description: "BANK ACTIVE EXPENSE",
		AmountCents: 1000, Type: -1, Occurrence: 1,
	}
	entry.Fingerprint = statement.Fingerprint(entry.Date, entry.Description, entry.Type, entry.AmountCents, entry.Occurrence)
	preview, err := repo.PrepareStatementPreview([]models.StatementEntry{entry})
	if err != nil {
		t.Fatalf("prepare manually reconciled match: %v", err)
	}
	if preview.Rows[0].Action != "skip" || !preview.Rows[0].MatchedReconciled || preview.Rows[0].MatchedTransactionID != activeID.String() {
		t.Fatalf("expected a manually reconciled match to be skipped by default: %#v", preview.Rows[0])
	}
	if err := repo.SetTransactionReconciled(activeID.String(), false); err != nil {
		t.Fatalf("unreconcile active transaction: %v", err)
	}
	stored, err := repo.GetTransactionByID(activeID.String())
	if err != nil {
		t.Fatalf("get unreconciled transaction: %v", err)
	}
	if stored.Reconciled {
		t.Fatal("expected manual reconciliation state to be removed")
	}
}

func TestUpdateArchiveAndRestoreTransaction(t *testing.T) {
	repo := newTestRepository(t)
	transactionID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: transactionID, Description: "Original expense", AmountCents: 5000,
		Date: "2026-08-10", Category: "Fixed Expenses", Active: true,
	})
	if err := repo.MarkAsNotified(transactionID.String(), "2026-08-10"); err != nil {
		t.Fatalf("mark original transaction as notified: %v", err)
	}

	updated := models.Transaction{
		UUID:          transactionID,
		Description:   "Updated expense",
		AmountCents:   7525,
		Date:          "2026-08-12",
		Category:      "Variable Expenses",
		Subcategory:   "Food",
		PaymentMethod: "Credit Card",
		Installments:  "1 of 3",
		Tags:          "#test, #updated",
		IsPaid:        true,
		Active:        true,
	}
	if err := repo.UpdateTransaction(updated); err != nil {
		t.Fatalf("update transaction: %v", err)
	}

	stored, err := repo.GetTransactionByID(transactionID.String())
	if err != nil {
		t.Fatalf("get updated transaction: %v", err)
	}
	if stored.Description != updated.Description ||
		stored.AmountCents != updated.AmountCents ||
		stored.Date != updated.Date ||
		stored.Category != updated.Category ||
		stored.Subcategory != updated.Subcategory ||
		stored.PaymentMethod != updated.PaymentMethod ||
		stored.Installments != updated.Installments ||
		stored.Tags != updated.Tags ||
		stored.IsPaid != updated.IsPaid {
		t.Fatalf("stored transaction does not match update: %#v", stored)
	}

	var notifiedAt string
	if err := repo.db.QueryRow(
		"SELECT notified_at FROM transactions WHERE uuid = ?;",
		transactionID.String(),
	).Scan(&notifiedAt); err != nil {
		t.Fatalf("read updated reminder state: %v", err)
	}
	if notifiedAt != "" {
		t.Fatalf("expected update to reset reminder state, got %q", notifiedAt)
	}

	if err := repo.SoftDeleteTransaction(transactionID.String()); err != nil {
		t.Fatalf("archive transaction: %v", err)
	}
	if err := repo.UpdateTransaction(updated); err == nil {
		t.Fatal("expected archived transaction update to fail")
	}
	if err := repo.RestoreTransaction(transactionID.String()); err != nil {
		t.Fatalf("restore transaction: %v", err)
	}
	if _, err := repo.GetTransactionByID(transactionID.String()); err != nil {
		t.Fatalf("get restored transaction: %v", err)
	}
	if err := repo.RestoreTransaction(transactionID.String()); err == nil {
		t.Fatal("expected restoring an active transaction to fail")
	}
}

func TestUpdateTransactionReconciliationDependsOnFinancialDetails(t *testing.T) {
	repo := newTestRepository(t)
	tests := []struct {
		name       string
		update     func(*models.Transaction)
		reconciled bool
	}{
		{"descriptive fields", func(tx *models.Transaction) {
			tx.Description = "Updated description"
			tx.Subcategory = "Updated subcategory"
			tx.PaymentMethod = "Updated payment method"
			tx.Tags = "updated tags"
		}, true},
		{"category of the same type", func(tx *models.Transaction) { tx.Category = "Variable Expenses" }, true},
		{"category of a different type", func(tx *models.Transaction) { tx.Category = "Incomes" }, false},
		{"date", func(tx *models.Transaction) { tx.Date = "2026-08-11" }, false},
		{"amount", func(tx *models.Transaction) { tx.AmountCents++ }, false},
		{"payment marked pending", func(tx *models.Transaction) { tx.IsPaid = false }, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transaction := models.Transaction{
				UUID: uuid.New(), Description: "Expense", AmountCents: 5000,
				Date: "2026-08-10", Category: "Fixed Expenses", Active: true, IsPaid: true,
			}
			saveTestTransaction(t, repo, transaction)
			if err := repo.SetTransactionReconciled(transaction.UUID.String(), true); err != nil {
				t.Fatalf("reconcile transaction: %v", err)
			}
			test.update(&transaction)
			if err := repo.UpdateTransaction(transaction); err != nil {
				t.Fatalf("update reconciled transaction: %v", err)
			}
			stored, err := repo.GetTransactionByID(transaction.UUID.String())
			if err != nil || stored.Reconciled != test.reconciled || stored.IsPaid != transaction.IsPaid {
				t.Fatalf("expected reconciled=%t, paid=%t: %#v, %v", test.reconciled, transaction.IsPaid, stored, err)
			}
		})
	}
}

func TestSaveTransactionRejectsInexactRange(t *testing.T) {
	repo := newTestRepository(t)
	testCases := []struct {
		name        string
		amountCents int64
	}{
		{name: "zero", amountCents: 0},
		{name: "negative", amountCents: -1},
		{name: "above JavaScript safe integer", amountCents: models.MaxSafeAmountCents + 1},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := repo.SaveTransaction(models.Transaction{
				UUID: uuid.New(), Description: testCase.name, AmountCents: testCase.amountCents,
				Date: "2026-08-01", Category: "Fixed Expenses", Active: true,
			})
			if err == nil {
				t.Fatal("expected invalid cent amount to be rejected")
			}
		})
	}
}

func TestSaveInstallmentTransactionsPreservesTotalAndClampsMonthlyDates(t *testing.T) {
	repo := newTestRepository(t)
	err := repo.SaveInstallmentTransactions(models.Transaction{
		Description: "Installment purchase", AmountCents: 10000, Date: "2027-01-31",
		Category: "Fixed Expenses", PaymentMethod: "Credit Card", Active: true,
	}, 3)
	if err != nil {
		t.Fatalf("save installment plan: %v", err)
	}

	transactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil {
		t.Fatalf("get installments: %v", err)
	}
	if len(transactions) != 3 {
		t.Fatalf("expected 3 installments, got %d", len(transactions))
	}
	want := map[string]struct {
		amount int64
		label  string
	}{
		"2027-01-31": {amount: 3334, label: "1/3"},
		"2027-02-28": {amount: 3333, label: "2/3"},
		"2027-03-31": {amount: 3333, label: "3/3"},
	}
	var total int64
	for _, transaction := range transactions {
		expected, exists := want[transaction.Date]
		if !exists {
			t.Errorf("unexpected installment date: %s", transaction.Date)
			continue
		}
		assertInt64Equal(t, transaction.Date+" amount", transaction.AmountCents, expected.amount)
		if transaction.Installments != expected.label {
			t.Errorf("%s: expected label %q, got %q", transaction.Date, expected.label, transaction.Installments)
		}
		total += transaction.AmountCents
	}
	assertInt64Equal(t, "installment total", total, 10000)
}

func TestSaveInstallmentTransactionsRejectsImpossiblePlanWithoutPartialRows(t *testing.T) {
	repo := newTestRepository(t)
	err := repo.SaveInstallmentTransactions(models.Transaction{
		Description: "Too many installments", AmountCents: 2, Date: "2027-01-01",
		Category: "Fixed Expenses", Active: true,
	}, 3)
	if err == nil {
		t.Fatal("expected a plan with less than one cent per installment to fail")
	}
	transactions, getErr := repo.GetTransactions(models.TransactionFilters{})
	if getErr != nil {
		t.Fatalf("get transactions after rejected plan: %v", getErr)
	}
	if len(transactions) != 0 {
		t.Fatalf("expected no partial installments, got %#v", transactions)
	}
}

func TestRecurringGenerationIsIdempotentAndClampsMonthlyDates(t *testing.T) {
	repo := newTestRepository(t)
	schedule := models.RecurringSchedule{
		UUID: uuid.New().String(), Description: "Monthly subscription", AmountCents: 1999,
		StartDate: "2027-01-31", EndDate: "2027-03-31", Frequency: "monthly",
		Category: "Fixed Expenses", IsPaid: false, Active: true,
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save recurring schedule: %v", err)
	}
	generated, err := repo.GenerateRecurringTransactions("2027-03-31")
	if err != nil {
		t.Fatalf("generate recurring transactions: %v", err)
	}
	if generated != 3 {
		t.Fatalf("expected 3 generated occurrences, got %d", generated)
	}
	generated, err = repo.GenerateRecurringTransactions("2027-03-31")
	if err != nil {
		t.Fatalf("repeat recurring generation: %v", err)
	}
	if generated != 0 {
		t.Fatalf("expected repeated generation to be idempotent, got %d new rows", generated)
	}

	transactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil {
		t.Fatalf("get recurring transactions: %v", err)
	}
	wantDates := map[string]bool{"2027-01-31": true, "2027-02-28": true, "2027-03-31": true}
	if len(transactions) != len(wantDates) {
		t.Fatalf("expected %d recurring transactions, got %d", len(wantDates), len(transactions))
	}
	for _, transaction := range transactions {
		if !wantDates[transaction.Date] || transaction.Installments != "Recurring: Monthly" {
			t.Errorf("unexpected recurring transaction: %#v", transaction)
		}
	}

	if err := repo.SoftDeleteRecurringSchedule(schedule.UUID); err != nil {
		t.Fatalf("stop recurring schedule: %v", err)
	}
	generated, err = repo.GenerateRecurringTransactions("2027-12-31")
	if err != nil {
		t.Fatalf("generate after stopping schedule: %v", err)
	}
	if generated != 0 {
		t.Fatalf("expected stopped schedule to generate no rows, got %d", generated)
	}
}

func TestRecurringOccurrenceSupportsWeeklyAndLeapYearSchedules(t *testing.T) {
	weeklyStart := time.Date(2027, time.January, 30, 0, 0, 0, 0, time.UTC)
	if got := recurringOccurrence(weeklyStart, "weekly", 2).Format("2006-01-02"); got != "2027-02-13" {
		t.Fatalf("expected weekly occurrence 2027-02-13, got %s", got)
	}
	leapStart := time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)
	if got := recurringOccurrence(leapStart, "yearly", 1).Format("2006-01-02"); got != "2025-02-28" {
		t.Fatalf("expected clamped yearly occurrence 2025-02-28, got %s", got)
	}
}

func TestBudgetSummariesUseActiveMonthlyExpensesAndSupportUpsert(t *testing.T) {
	repo := newTestRepository(t)
	transactions := []models.Transaction{
		{UUID: uuid.New(), Description: "Paid expense", AmountCents: 10000, Date: "2027-02-01", Category: "Variable Expenses", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Pending expense", AmountCents: 7500, Date: "2027-02-28", Category: "Variable Expenses", IsPaid: false, Active: true},
		{UUID: uuid.New(), Description: "Archived expense", AmountCents: 5000, Date: "2027-02-10", Category: "Variable Expenses", Active: false},
		{UUID: uuid.New(), Description: "Outside month", AmountCents: 3000, Date: "2027-03-01", Category: "Variable Expenses", Active: true},
		{UUID: uuid.New(), Description: "Income", AmountCents: 90000, Date: "2027-02-10", Category: "Incomes", Active: true},
	}
	for _, transaction := range transactions {
		saveTestTransaction(t, repo, transaction)
	}
	if err := repo.SaveBudget("2027-02", "Variable Expenses", 15000); err != nil {
		t.Fatalf("save budget: %v", err)
	}

	summaries, err := repo.GetBudgetSummaries("2027-02")
	if err != nil {
		t.Fatalf("get budget summaries: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected one budget, got %#v", summaries)
	}
	summary := summaries[0]
	assertInt64Equal(t, "budget limit", summary.LimitCents, 15000)
	assertInt64Equal(t, "budget spent", summary.SpentCents, 17500)
	assertInt64Equal(t, "budget remaining", summary.RemainingCents, -2500)
	assertFloatEqual(t, "budget percentage", summary.PercentageUsed, 116.6666666667)
	if !summary.OverBudget {
		t.Fatal("expected budget to be over its limit")
	}

	if err := repo.SaveBudget("2027-02", "Variable Expenses", 20000); err != nil {
		t.Fatalf("replace budget: %v", err)
	}
	summaries, err = repo.GetBudgetSummaries("2027-02")
	if err != nil {
		t.Fatalf("get replaced budget: %v", err)
	}
	if len(summaries) != 1 || summaries[0].LimitCents != 20000 || summaries[0].OverBudget {
		t.Fatalf("unexpected replaced budget: %#v", summaries)
	}
	if err := repo.SaveBudget("2027-02", "Incomes", 10000); err == nil {
		t.Fatal("expected an income category budget to be rejected")
	}
	if err := repo.DeleteBudget("2027-02", "Variable Expenses"); err != nil {
		t.Fatalf("delete budget: %v", err)
	}
}

func TestCategoryChangesPreservePlanningReferencesAndStopArchivedRules(t *testing.T) {
	repo := newTestRepository(t)
	if err := repo.AddCategory("Travel Expenses", -1); err != nil {
		t.Fatalf("add planning category: %v", err)
	}
	categories, err := repo.GetCategories()
	if err != nil {
		t.Fatalf("get planning category: %v", err)
	}
	var categoryID string
	for _, category := range categories {
		if category.Name == "Travel Expenses" {
			categoryID = category.UUID
		}
	}
	if categoryID == "" {
		t.Fatal("expected planning category")
	}
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Trip", AmountCents: 5000,
		Date: "2027-04-10", Category: "Travel Expenses", Active: true, IsPaid: true, Reconciled: true,
	})
	if err := repo.SaveBudget("2027-04", "Travel Expenses", 10000); err != nil {
		t.Fatalf("save planning category budget: %v", err)
	}
	schedule := models.RecurringSchedule{
		UUID: uuid.New().String(), Description: "Travel savings", AmountCents: 2000,
		StartDate: "2027-04-01", Frequency: "monthly", Category: "Travel Expenses", Active: true,
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save planning category recurrence: %v", err)
	}

	if err := repo.UpdateCategory(categoryID, "Travel and Leisure", -1); err != nil {
		t.Fatalf("rename planning category: %v", err)
	}
	transactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil || len(transactions) != 1 || transactions[0].Category != "Travel and Leisure" || !transactions[0].Reconciled {
		t.Fatalf("expected the category reference to change while preserving reconciliation: %#v, %v", transactions, err)
	}
	budgets, err := repo.GetBudgetSummaries("2027-04")
	if err != nil || len(budgets) != 1 || budgets[0].Category != "Travel and Leisure" {
		t.Fatalf("expected budget category reference to be renamed: %#v, %v", budgets, err)
	}
	schedules, err := repo.GetRecurringSchedules()
	if err != nil || len(schedules) != 1 || schedules[0].Category != "Travel and Leisure" {
		t.Fatalf("expected recurring category reference to be renamed: %#v, %v", schedules, err)
	}

	if err := repo.SoftDeleteCategory(categoryID); err != nil {
		t.Fatalf("archive planning category: %v", err)
	}
	schedules, err = repo.GetRecurringSchedules()
	if err != nil {
		t.Fatalf("get schedules after category archive: %v", err)
	}
	if len(schedules) != 0 {
		t.Fatalf("expected category archive to stop recurring rules, got %#v", schedules)
	}
	budgets, err = repo.GetBudgetSummaries("2027-04")
	if err != nil || len(budgets) != 0 {
		t.Fatalf("expected archived category to be excluded from budget summaries: %#v, %v", budgets, err)
	}
	backup, err := repo.BuildBackup(time.Now())
	if err != nil || len(backup.Budgets) != 1 || len(backup.Transactions) != 1 || !backup.Transactions[0].Active {
		t.Fatalf("expected category archive to retain its budget and transaction in the backup: %#v, %v", backup, err)
	}
}

func TestChangingCategoryTypeResetsReconciliationAndRemovesBudget(t *testing.T) {
	repo := newTestRepository(t)
	categories, err := repo.GetCategories()
	if err != nil {
		t.Fatalf("get seed categories: %v", err)
	}
	var categoryID string
	for _, category := range categories {
		if category.Name == "Fixed Expenses" {
			categoryID = category.UUID
		}
	}
	transactionID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: transactionID, Description: "Recorded amount", AmountCents: 5000,
		Date: "2027-04-10", Category: "Fixed Expenses", Active: true, IsPaid: true, Reconciled: true,
	})
	if err := repo.SaveBudget("2027-04", "Fixed Expenses", 10000); err != nil {
		t.Fatalf("save expense budget: %v", err)
	}
	if err := repo.UpdateCategory(categoryID, "Regular Income", 1); err != nil {
		t.Fatalf("change column to income: %v", err)
	}
	stored, err := repo.GetTransactionByID(transactionID.String())
	if err != nil || stored.Category != "Regular Income" || stored.Reconciled || !stored.IsPaid {
		t.Fatalf("expected only the category and reconciliation state to change: %#v, %v", stored, err)
	}
	backup, err := repo.BuildBackup(time.Now())
	if err != nil || len(backup.Budgets) != 0 {
		t.Fatalf("expected the incompatible expense budget to be removed: %#v, %v", backup.Budgets, err)
	}
}

func TestSettingArchiveRestoreAndDuplicateErrors(t *testing.T) {
	repo := newTestRepository(t)

	foodID := uuid.New().String()
	travelID := uuid.New().String()
	if err := repo.SaveSetting("subcategories", models.SettingItem{UUID: foodID, Name: " Food ", Active: true}); err != nil {
		t.Fatalf("save setting: %v", err)
	}
	if err := repo.SaveSetting("subcategories", models.SettingItem{UUID: travelID, Name: "Travel", Active: true}); err != nil {
		t.Fatalf("save second setting: %v", err)
	}

	if err := repo.SaveSetting("subcategories", models.SettingItem{UUID: uuid.New().String(), Name: "Food", Active: true}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate active error, got: %v", err)
	}

	if err := repo.SoftDeleteSetting("subcategories", foodID); err != nil {
		t.Fatalf("archive setting: %v", err)
	}

	active, err := repo.GetSettings("subcategories")
	if err != nil || len(active) != 1 || active[0].UUID != travelID {
		t.Fatalf("expected only Travel in active settings, got %#v, %v", active, err)
	}
	all, err := repo.ListSettings("subcategories")
	if err != nil || len(all) != 2 || !all[0].Active || all[0].UUID != travelID || all[1].Active || all[1].UUID != foodID {
		t.Fatalf("expected active then archived items in ListSettings, got %#v, %v", all, err)
	}

	if err := repo.SaveSetting("subcategories", models.SettingItem{UUID: uuid.New().String(), Name: "Food", Active: true}); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected archived conflict error on save, got: %v", err)
	}
	if err := repo.UpdateSetting("subcategories", models.SettingItem{UUID: travelID, Name: "Food"}); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected archived conflict error on update, got: %v", err)
	}

	if err := repo.RestoreSetting("subcategories", foodID); err != nil {
		t.Fatalf("restore setting: %v", err)
	}
	if err := repo.RestoreSetting("subcategories", foodID); err == nil {
		t.Fatal("expected restoring an active setting to fail")
	}
	active, err = repo.GetSettings("subcategories")
	if err != nil || len(active) != 2 {
		t.Fatalf("expected both items active after restore, got %#v, %v", active, err)
	}
}

func TestCategoryArchiveRestoreAndDuplicateErrors(t *testing.T) {
	repo := newTestRepository(t)

	if err := repo.AddCategory(" Subscriptions ", -1); err != nil {
		t.Fatalf("add category: %v", err)
	}
	if err := repo.AddCategory("Subscriptions", -1); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate active category error, got: %v", err)
	}

	categories, err := repo.GetCategories()
	if err != nil {
		t.Fatalf("get categories: %v", err)
	}
	var subsID, fixedID string
	for _, cat := range categories {
		if cat.Name == "Subscriptions" {
			subsID = cat.UUID
		}
		if cat.Name == "Fixed Expenses" {
			fixedID = cat.UUID
		}
	}
	if subsID == "" || fixedID == "" {
		t.Fatalf("expected Subscriptions and Fixed Expenses categories, got %#v", categories)
	}

	scheduleID := uuid.New().String()
	if err := repo.SaveRecurringSchedule(models.RecurringSchedule{
		UUID: scheduleID, Description: "Streaming", AmountCents: 2990,
		StartDate: "2027-01-10", Frequency: "monthly", Category: "Subscriptions",
	}); err != nil {
		t.Fatalf("save recurring schedule: %v", err)
	}

	if err := repo.SoftDeleteCategory(subsID); err != nil {
		t.Fatalf("archive category: %v", err)
	}

	active, err := repo.GetCategories()
	if err != nil {
		t.Fatalf("get active categories: %v", err)
	}
	for _, cat := range active {
		if cat.UUID == subsID {
			t.Fatalf("archived category should not appear in GetCategories: %#v", active)
		}
	}

	all, err := repo.ListCategories()
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	if len(all) != len(active)+1 || all[len(all)-1].UUID != subsID || all[len(all)-1].Active {
		t.Fatalf("expected archived Subscriptions at end of ListCategories, got %#v", all)
	}

	if err := repo.AddCategory("Subscriptions", -1); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected archived conflict error on AddCategory, got: %v", err)
	}
	if err := repo.UpdateCategory(fixedID, "Subscriptions", -1); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("expected archived conflict error on UpdateCategory, got: %v", err)
	}

	if err := repo.RestoreCategory(subsID); err != nil {
		t.Fatalf("restore category: %v", err)
	}
	if err := repo.RestoreCategory(subsID); err == nil {
		t.Fatal("expected restoring an active category to fail")
	}

	active, err = repo.GetCategories()
	if err != nil || len(active) != len(all) {
		t.Fatalf("expected restored category in GetCategories, got %#v, %v", active, err)
	}
	schedules, err := repo.ListRecurringSchedules()
	if err != nil || len(schedules) != 1 || schedules[0].Active {
		t.Fatalf("expected stopped recurring schedule to remain stopped after category restore, got %#v, %v", schedules, err)
	}
}

func TestUpdateSettingPropagatesRenameToTransactionsAndRecurringRules(t *testing.T) {
	repo := newTestRepository(t)

	saveSetting := func(table string, name string) string {
		t.Helper()
		id := uuid.New().String()
		if err := repo.SaveSetting(table, models.SettingItem{UUID: id, Name: name, Active: true}); err != nil {
			t.Fatalf("save %s %q: %v", table, name, err)
		}
		return id
	}
	foodID := saveSetting("subcategories", "Food")
	cardID := saveSetting("payment_methods", "Card")
	saveSetting("payment_methods", "Cash")
	tripID := saveSetting("tags", "trip")

	activeID := uuid.New()
	archivedID := uuid.New()
	unrelatedID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: activeID, Description: "Market", AmountCents: 1000, Date: "2027-03-01",
		Category: "Variable Expenses", Subcategory: "Food", PaymentMethod: "Card",
		Tags: "trip, fun, travel", IsPaid: true, Reconciled: true, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: archivedID, Description: "Old dinner", AmountCents: 2000, Date: "2027-02-01",
		Category: "Variable Expenses", Subcategory: "Food", PaymentMethod: "Card",
		Tags: "trippy, getaway", Active: false,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: unrelatedID, Description: "Mall lunch", AmountCents: 3000, Date: "2027-03-02",
		Category: "Variable Expenses", Subcategory: "Food Court", PaymentMethod: "Cash",
		Tags: "", Active: true,
	})
	scheduleID := uuid.New().String()
	if err := repo.SaveRecurringSchedule(models.RecurringSchedule{
		UUID: scheduleID, Description: "Weekly groceries", AmountCents: 1500,
		StartDate: "2027-03-01", Frequency: "weekly", Category: "Variable Expenses",
		Subcategory: "Food", PaymentMethod: "Card", Tags: "trip",
	}); err != nil {
		t.Fatalf("save recurring schedule: %v", err)
	}

	if err := repo.UpdateSetting("subcategories", models.SettingItem{UUID: foodID, Name: " Groceries "}); err != nil {
		t.Fatalf("rename subcategory: %v", err)
	}
	if err := repo.UpdateSetting("payment_methods", models.SettingItem{UUID: cardID, Name: "Credit Card"}); err != nil {
		t.Fatalf("rename payment method: %v", err)
	}
	if err := repo.UpdateSetting("tags", models.SettingItem{UUID: tripID, Name: "travel"}); err != nil {
		t.Fatalf("rename tag: %v", err)
	}

	// A rename that conflicts with an existing name must leave every reference untouched.
	if err := repo.UpdateSetting("payment_methods", models.SettingItem{UUID: cardID, Name: "Cash"}); err == nil {
		t.Fatal("expected a duplicate payment method rename to fail")
	}

	transactions, err := repo.GetTransactions(models.TransactionFilters{IncludeArchived: true})
	if err != nil {
		t.Fatalf("get transactions: %v", err)
	}
	byID := make(map[uuid.UUID]models.Transaction, len(transactions))
	for _, transaction := range transactions {
		byID[transaction.UUID] = transaction
	}

	active := byID[activeID]
	if active.Subcategory != "Groceries" || active.PaymentMethod != "Credit Card" || active.Tags != "travel, fun" {
		t.Fatalf("expected the active transaction references to be renamed and tags deduplicated, got %#v", active)
	}
	if !active.Reconciled || !active.IsPaid {
		t.Fatalf("expected the rename to preserve payment and reconciliation state, got %#v", active)
	}
	archived := byID[archivedID]
	if archived.Subcategory != "Groceries" || archived.PaymentMethod != "Credit Card" || archived.Tags != "trippy, getaway" {
		t.Fatalf("expected archived references renamed without touching partial tag matches, got %#v", archived)
	}
	unrelated := byID[unrelatedID]
	if unrelated.Subcategory != "Food Court" || unrelated.PaymentMethod != "Cash" {
		t.Fatalf("expected unrelated values to remain unchanged, got %#v", unrelated)
	}

	schedules, err := repo.ListRecurringSchedules()
	if err != nil || len(schedules) != 1 {
		t.Fatalf("list recurring schedules: %#v, %v", schedules, err)
	}
	if schedules[0].Subcategory != "Groceries" || schedules[0].PaymentMethod != "Credit Card" || schedules[0].Tags != "travel" {
		t.Fatalf("expected recurring rule references to be renamed, got %#v", schedules[0])
	}

	// Renaming to the same name is a no-op and still succeeds.
	if err := repo.UpdateSetting("tags", models.SettingItem{UUID: tripID, Name: "travel"}); err != nil {
		t.Fatalf("rename tag to the same name: %v", err)
	}
	// Archived items cannot be renamed.
	if err := repo.SoftDeleteSetting("subcategories", foodID); err != nil {
		t.Fatalf("archive subcategory: %v", err)
	}
	if err := repo.UpdateSetting("subcategories", models.SettingItem{UUID: foodID, Name: "Supermarket"}); err == nil {
		t.Fatal("expected renaming an archived subcategory to fail")
	}
}

func TestReplaceTag(t *testing.T) {
	testCases := []struct {
		name    string
		tags    string
		want    string
		changed bool
	}{
		{name: "replaces exact tag", tags: "trip, fun", want: "travel, fun", changed: true},
		{name: "ignores partial matches", tags: "trippy,roadtrip", want: "trippy,roadtrip", changed: false},
		{name: "removes duplicates created by the rename", tags: "travel,trip", want: "travel", changed: true},
		{name: "trims spaces and drops empty entries", tags: " trip ,, fun ", want: "travel, fun", changed: true},
		{name: "is case sensitive", tags: "Trip", want: "Trip", changed: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, changed := replaceTag(testCase.tags, "trip", "travel")
			if got != testCase.want || changed != testCase.changed {
				t.Fatalf("expected (%q, %v), got (%q, %v)", testCase.want, testCase.changed, got, changed)
			}
		})
	}
}

func TestSetTransactionPaidUpdatesStateAndClearsReconciliationWhenPending(t *testing.T) {
	repo := newTestRepository(t)

	id := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: id, Description: "Water bill", AmountCents: 4500,
		Date: "2027-04-10", Category: "Fixed Expenses", IsPaid: false, Active: true,
	})
	if err := repo.MarkAsNotified(id.String(), "2027-04-10"); err != nil {
		t.Fatalf("mark as notified: %v", err)
	}

	if err := repo.SetTransactionPaid(id.String(), true); err != nil {
		t.Fatalf("mark as paid: %v", err)
	}
	stored, err := repo.GetTransactionByID(id.String())
	if err != nil || !stored.IsPaid || stored.Reconciled {
		t.Fatalf("expected paid and unreconciled transaction, got %#v, %v", stored, err)
	}

	if err := repo.SetTransactionReconciled(id.String(), true); err != nil {
		t.Fatalf("reconcile transaction: %v", err)
	}
	if err := repo.SetTransactionPaid(id.String(), false); err != nil {
		t.Fatalf("mark as pending: %v", err)
	}
	stored, err = repo.GetTransactionByID(id.String())
	if err != nil || stored.IsPaid || stored.Reconciled {
		t.Fatalf("expected pending and unreconciled transaction, got %#v, %v", stored, err)
	}

	pending, err := repo.GetPendingNotifications("2027-04-10")
	if err != nil || len(pending) != 1 || pending[0].UUID != id {
		t.Fatalf("expected pending transaction to be eligible for reminders, got %#v, %v", pending, err)
	}

	if err := repo.SoftDeleteTransaction(id.String()); err != nil {
		t.Fatalf("archive transaction: %v", err)
	}
	if err := repo.SetTransactionPaid(id.String(), true); err == nil {
		t.Fatal("expected toggling payment state on an archived transaction to fail")
	}
}

func TestStatementImportMatchesWithinDateWindowAndOrdersClosestFirst(t *testing.T) {
	repo := newTestRepository(t)

	withinTwoDaysID := uuid.New()
	outsideWindowID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: withinTwoDaysID, Description: "Card purchase", AmountCents: 4200,
		Date: "2026-08-25", Category: "Variable Expenses", Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: outsideWindowID, Description: "Older purchase", AmountCents: 4200,
		Date: "2026-08-23", Category: "Variable Expenses", Active: true,
	})

	entry := models.StatementEntry{
		RowNumber: 2, Date: "2026-08-27", Description: "CARD SETTLEMENT",
		AmountCents: 4200, Type: -1, Occurrence: 1,
	}
	entry.Fingerprint = statement.Fingerprint(entry.Date, entry.Description, entry.Type, entry.AmountCents, entry.Occurrence)

	preview, err := repo.PrepareStatementPreview([]models.StatementEntry{entry})
	if err != nil {
		t.Fatalf("prepare preview with near-date match: %v", err)
	}
	row := preview.Rows[0]
	if row.Action != "reconcile" || row.MatchedTransactionID != withinTwoDaysID.String() || len(row.Candidates) != 1 || row.Candidates[0].Date != "2026-08-25" {
		t.Fatalf("expected single near-date match within 3 days, got %#v", row)
	}

	// Adding an exact-date transaction should rank it first ahead of the 2-day-old candidate.
	exactDayID := uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: exactDayID, Description: "Same day purchase", AmountCents: 4200,
		Date: "2026-08-27", Category: "Variable Expenses", Active: true,
	})
	ambiguousPreview, err := repo.PrepareStatementPreview([]models.StatementEntry{entry})
	if err != nil {
		t.Fatalf("prepare preview with exact and near-date matches: %v", err)
	}
	candidates := ambiguousPreview.Rows[0].Candidates
	if len(candidates) != 2 || candidates[0].TransactionID != exactDayID.String() || candidates[1].TransactionID != withinTwoDaysID.String() {
		t.Fatalf("expected exact-date candidate first then near-date candidate, got %#v", candidates)
	}

	// Reconciling a transaction outside the ±3 day window must be rejected.
	outOfWindowRow := ambiguousPreview.Rows[0]
	outOfWindowRow.Action = "reconcile"
	outOfWindowRow.MatchedTransactionID = outsideWindowID.String()
	if _, err := repo.ImportStatementRows([]models.StatementEntry{outOfWindowRow}, models.StatementImportOptions{}); err == nil {
		t.Fatal("expected reconciling a transaction outside the 3-day window to fail")
	}

	// Reconciling the near-date transaction within ±3 days must succeed.
	nearDateRow := ambiguousPreview.Rows[0]
	nearDateRow.Action = "reconcile"
	nearDateRow.MatchedTransactionID = withinTwoDaysID.String()
	result, err := repo.ImportStatementRows([]models.StatementEntry{nearDateRow}, models.StatementImportOptions{})
	if err != nil || result.ReconciledCount != 1 {
		t.Fatalf("expected near-date reconciliation to succeed, got %#v, %v", result, err)
	}
	stored, err := repo.GetTransactionByID(withinTwoDaysID.String())
	if err != nil || !stored.Reconciled || !stored.IsPaid {
		t.Fatalf("expected near-date transaction to be reconciled and paid, got %#v, %v", stored, err)
	}
}

func TestStatementImportUsesRowMetadataOverridesAndDefaults(t *testing.T) {
	repo := newTestRepository(t)

	strPtr := func(value string) *string { return &value }
	entries := []models.StatementEntry{
		{RowNumber: 2, Date: "2026-09-01", Description: "Inherited row", AmountCents: 1000, Type: -1, Occurrence: 1, Action: "import"},
		{
			RowNumber: 3, Date: "2026-09-02", Description: "Overridden row", AmountCents: 2000, Type: -1, Occurrence: 1, Action: "import",
			Subcategory: strPtr(" Coffee "), PaymentMethod: strPtr(" Debit "), Tags: strPtr(" work, morning "),
		},
		{
			RowNumber: 4, Date: "2026-09-03", Description: "Cleared row", AmountCents: 3000, Type: -1, Occurrence: 1, Action: "import",
			Subcategory: strPtr(""), PaymentMethod: strPtr(""), Tags: strPtr(""),
		},
	}
	for index := range entries {
		e := &entries[index]
		e.Fingerprint = statement.Fingerprint(e.Date, e.Description, e.Type, e.AmountCents, e.Occurrence)
	}

	options := models.StatementImportOptions{
		ExpenseCategory: "Variable Expenses",
		Subcategory:     "Bills",
		PaymentMethod:   "Credit Card",
		Tags:            "statement",
	}
	result, err := repo.ImportStatementRows(entries, options)
	if err != nil || result.ImportedCount != 3 {
		t.Fatalf("import rows with metadata overrides: %#v, %v", result, err)
	}

	transactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil || len(transactions) != 3 {
		t.Fatalf("fetch imported transactions: %#v, %v", transactions, err)
	}
	byDesc := make(map[string]models.Transaction, len(transactions))
	for _, tx := range transactions {
		byDesc[tx.Description] = tx
	}

	if got := byDesc["Inherited row"]; got.Subcategory != "Bills" || got.PaymentMethod != "Credit Card" || got.Tags != "statement" {
		t.Fatalf("expected batch defaults on inherited row, got %#v", got)
	}
	if got := byDesc["Overridden row"]; got.Subcategory != "Coffee" || got.PaymentMethod != "Debit" || got.Tags != "work, morning" {
		t.Fatalf("expected trimmed row overrides, got %#v", got)
	}
	if got := byDesc["Cleared row"]; got.Subcategory != "" || got.PaymentMethod != "" || got.Tags != "" {
		t.Fatalf("expected explicit empty overrides to clear batch defaults, got %#v", got)
	}
}

func TestCopyBudgetsFromPreviousMonthCopiesActiveExpenseBudgetsWithoutOverwriting(t *testing.T) {
	repo := newTestRepository(t)

	if _, err := repo.CopyBudgetsFromPreviousMonth("bad-month"); err == nil {
		t.Fatal("expected invalid month to fail")
	}
	if _, err := repo.CopyBudgetsFromPreviousMonth("2027-01"); err == nil || !strings.Contains(err.Error(), "2026-12") {
		t.Fatalf("expected missing previous month budgets error, got: %v", err)
	}

	if err := repo.AddCategory("Old Bills", -1); err != nil {
		t.Fatalf("add expense category: %v", err)
	}
	if err := repo.SaveBudget("2026-12", "Fixed Expenses", 100000); err != nil {
		t.Fatalf("save Dec Fixed Expenses budget: %v", err)
	}
	if err := repo.SaveBudget("2026-12", "Variable Expenses", 50000); err != nil {
		t.Fatalf("save Dec Variable Expenses budget: %v", err)
	}
	if err := repo.SaveBudget("2026-12", "Old Bills", 20000); err != nil {
		t.Fatalf("save Dec Old Bills budget: %v", err)
	}
	var oldBillsID string
	if err := repo.db.QueryRow("SELECT uuid FROM categories WHERE name = ?;", "Old Bills").Scan(&oldBillsID); err != nil {
		t.Fatalf("read Old Bills category: %v", err)
	}
	if err := repo.SoftDeleteCategory(oldBillsID); err != nil {
		t.Fatalf("archive Old Bills category: %v", err)
	}

	// Pre-existing limit in January must not be overwritten.
	if err := repo.SaveBudget("2027-01", "Fixed Expenses", 120000); err != nil {
		t.Fatalf("save Jan Fixed Expenses budget: %v", err)
	}

	copied, err := repo.CopyBudgetsFromPreviousMonth("2027-01")
	if err != nil || copied != 1 {
		t.Fatalf("expected 1 missing active budget copied across year rollover, got %d, %v", copied, err)
	}

	summaries, err := repo.GetBudgetSummaries("2027-01")
	if err != nil || len(summaries) != 2 {
		t.Fatalf("expected 2 budgets in 2027-01, got %#v, %v", summaries, err)
	}
	byCategory := make(map[string]int64, len(summaries))
	for _, summary := range summaries {
		byCategory[summary.Category] = summary.LimitCents
	}
	if byCategory["Fixed Expenses"] != 120000 || byCategory["Variable Expenses"] != 50000 {
		t.Fatalf("unexpected copied budget limits: %#v", byCategory)
	}

	// Copying again when all categories are already budgeted is a safe no-op returning 0.
	copiedAgain, err := repo.CopyBudgetsFromPreviousMonth("2027-01")
	if err != nil || copiedAgain != 0 {
		t.Fatalf("expected 0 copied on repeat copy, got %d, %v", copiedAgain, err)
	}
}

func TestGetIncomeReportGroupsActiveIncomeAndExcludesExpensesAndArchived(t *testing.T) {
	repo := newTestRepository(t)

	if err := repo.AddCategory("Freelance", 1); err != nil {
		t.Fatalf("add Freelance category: %v", err)
	}
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Salary", AmountCents: 400000, Date: "2027-02-05",
		Category: "Incomes", Subcategory: "Payroll", PaymentMethod: "Bank Transfer", Tags: "job",
		IsPaid: true, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Client invoice", AmountCents: 100000, Date: "2027-02-20",
		Category: "Freelance", Subcategory: "Consulting", PaymentMethod: "PIX", Tags: "side",
		IsPaid: false, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Archived bonus", AmountCents: 50000, Date: "2027-02-15",
		Category: "Incomes", IsPaid: true, Active: false,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Rent", AmountCents: 150000, Date: "2027-02-10",
		Category: "Fixed Expenses", IsPaid: true, Active: true,
	})

	report, err := repo.GetIncomeReport("2027-02-01", "2027-02-28")
	if err != nil {
		t.Fatalf("get income report: %v", err)
	}
	assertInt64Equal(t, "total income", report.TotalExpensesCents, 500000)
	assertInt64Equal(t, "received income", report.PaidExpensesCents, 400000)
	assertInt64Equal(t, "pending income", report.PendingExpensesCents, 100000)
	if report.TransactionCount != 2 {
		t.Fatalf("expected 2 income transactions, got %d", report.TransactionCount)
	}
	assertReportGroup(t, report.ByCategory, "Incomes", 400000, 400000, 0, 1, 80.0)
	assertReportGroup(t, report.ByCategory, "Freelance", 100000, 0, 100000, 1, 20.0)
	assertReportGroup(t, report.BySubcategory, "Payroll", 400000, 400000, 0, 1, 80.0)
	assertReportGroup(t, report.ByPaymentMethod, "PIX", 100000, 0, 100000, 1, 20.0)
	assertReportGroup(t, report.ByTag, "job", 400000, 400000, 0, 1, 80.0)
}

func TestGetCashFlowReportBuildsMonthlyEvolutionIncludingEmptyMonths(t *testing.T) {
	repo := newTestRepository(t)

	if _, err := repo.GetCashFlowReport("2027-02-01", "2027-01-01"); err == nil {
		t.Fatal("expected start after end to fail")
	}

	// Nov 2026: 3000 received income, 1200 paid expense, 300 pending expense.
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Nov salary", AmountCents: 300000, Date: "2026-11-05",
		Category: "Incomes", IsPaid: true, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Nov rent", AmountCents: 120000, Date: "2026-11-10",
		Category: "Fixed Expenses", IsPaid: true, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Nov bill", AmountCents: 30000, Date: "2026-11-20",
		Category: "Variable Expenses", IsPaid: false, Active: true,
	})
	// Dec 2026: only an archived expense (must remain zero in active cash flow).
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Archived Dec", AmountCents: 99900, Date: "2026-12-12",
		Category: "Variable Expenses", IsPaid: true, Active: false,
	})
	// Jan 2027: 1000 pending income, 2000 paid expense.
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Jan invoice", AmountCents: 100000, Date: "2027-01-15",
		Category: "Incomes", IsPaid: false, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: "Jan travel", AmountCents: 200000, Date: "2027-01-22",
		Category: "Variable Expenses", IsPaid: true, Active: true,
	})

	report, err := repo.GetCashFlowReport("2026-11-01", "2027-01-31")
	if err != nil {
		t.Fatalf("get cash flow report: %v", err)
	}
	if len(report.Months) != 3 {
		t.Fatalf("expected 3 months including empty Dec 2026, got %#v", report.Months)
	}

	nov, dec, jan := report.Months[0], report.Months[1], report.Months[2]
	if nov.Month != "2026-11" || dec.Month != "2026-12" || jan.Month != "2027-01" {
		t.Fatalf("unexpected month sequence: %#v", report.Months)
	}
	assertInt64Equal(t, "nov actual balance", nov.ActualBalanceCents, 180000)
	assertInt64Equal(t, "nov expected balance", nov.ExpectedBalanceCents, 150000)
	assertInt64Equal(t, "dec income", dec.TotalIncomeCents, 0)
	assertInt64Equal(t, "dec expenses", dec.TotalExpensesCents, 0)
	assertInt64Equal(t, "jan actual balance", jan.ActualBalanceCents, -200000)
	assertInt64Equal(t, "jan expected balance", jan.ExpectedBalanceCents, -100000)

	assertInt64Equal(t, "total income", report.TotalIncomeCents, 400000)
	assertInt64Equal(t, "received income", report.ReceivedIncomeCents, 300000)
	assertInt64Equal(t, "pending income", report.PendingIncomeCents, 100000)
	assertInt64Equal(t, "total expenses", report.TotalExpensesCents, 350000)
	assertInt64Equal(t, "paid expenses", report.PaidExpensesCents, 320000)
	assertInt64Equal(t, "pending expenses", report.PendingExpensesCents, 30000)
	assertInt64Equal(t, "overall actual balance", report.ActualBalanceCents, -20000)
	assertInt64Equal(t, "overall expected balance", report.ExpectedBalanceCents, 50000)
	if !report.HasIncome {
		t.Fatal("expected HasIncome to be true")
	}
	assertFloatEqual(t, "savings rate", report.SavingsRate, 12.5)
}

func TestGetTransactionsPageSupportsAdvancedFiltersAndPagination(t *testing.T) {
	repo := newTestRepository(t)

	strPtr := func(value string) *string { return &value }
	intPtr := func(value int64) *int64 { return &value }

	fixtures := []models.Transaction{
		{UUID: uuid.New(), Description: "Flight", AmountCents: 90000, Date: "2027-05-05", Category: "Variable Expenses", Subcategory: "Travel", PaymentMethod: "Credit Card", Tags: "trip, work", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Hotel", AmountCents: 50000, Date: "2027-05-04", Category: "Variable Expenses", Subcategory: "Travel", PaymentMethod: "Credit Card", Tags: "trippy, fun", IsPaid: false, Active: true},
		{UUID: uuid.New(), Description: "Lunch", AmountCents: 4500, Date: "2027-05-03", Category: "Variable Expenses", Subcategory: "Food", PaymentMethod: "PIX", Tags: "work", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Coffee", AmountCents: 1200, Date: "2027-05-02", Category: "Variable Expenses", Subcategory: "Food", PaymentMethod: "Cash", Tags: "", IsPaid: true, Active: true},
		{UUID: uuid.New(), Description: "Archived Ticket", AmountCents: 30000, Date: "2027-05-01", Category: "Variable Expenses", Subcategory: "Travel", PaymentMethod: "PIX", Tags: "trip", IsPaid: false, Active: false},
	}
	for _, tx := range fixtures {
		saveTestTransaction(t, repo, tx)
	}

	// Exact tag filter: "trip" matches "trip, work" and does NOT match "trippy, fun".
	tagPage, err := repo.GetTransactionsPage(models.TransactionFilters{Tag: strPtr("trip")})
	if err != nil || tagPage.TotalCount != 1 || len(tagPage.Items) != 1 || tagPage.Items[0].Description != "Flight" {
		t.Fatalf("expected exact tag filter to match only Flight, got %#v, %v", tagPage, err)
	}

	// Subcategory + PaymentMethod + Amount range filter.
	comboPage, err := repo.GetTransactionsPage(models.TransactionFilters{
		Subcategory:    strPtr("Food"),
		PaymentMethod:  strPtr("PIX"),
		MinAmountCents: intPtr(2000),
		MaxAmountCents: intPtr(10000),
	})
	if err != nil || comboPage.TotalCount != 1 || comboPage.Items[0].Description != "Lunch" {
		t.Fatalf("expected combined filter to match only Lunch, got %#v, %v", comboPage, err)
	}

	// Multi-field search matches payment method and tags too.
	searchPage, err := repo.GetTransactionsPage(models.TransactionFilters{Search: strPtr("trippy")})
	if err != nil || searchPage.TotalCount != 1 || searchPage.Items[0].Description != "Hotel" {
		t.Fatalf("expected search filter to match Hotel by tag, got %#v, %v", searchPage, err)
	}

	// OnlyArchived returns only archived rows.
	archivedPage, err := repo.GetTransactionsPage(models.TransactionFilters{OnlyArchived: true})
	if err != nil || archivedPage.TotalCount != 1 || archivedPage.Items[0].Description != "Archived Ticket" {
		t.Fatalf("expected OnlyArchived to match Archived Ticket, got %#v, %v", archivedPage, err)
	}

	// Pagination returns exact slices and clamps out-of-range page numbers.
	page1, err := repo.GetTransactionsPage(models.TransactionFilters{Page: 1, PageSize: 2})
	if err != nil || page1.TotalCount != 4 || len(page1.Items) != 2 || page1.Items[0].Description != "Flight" || page1.Items[1].Description != "Hotel" {
		t.Fatalf("unexpected page 1: %#v, %v", page1, err)
	}
	pageClamped, err := repo.GetTransactionsPage(models.TransactionFilters{Page: 99, PageSize: 2})
	if err != nil || pageClamped.Page != 2 || len(pageClamped.Items) != 2 || pageClamped.Items[0].Description != "Lunch" || pageClamped.Items[1].Description != "Coffee" {
		t.Fatalf("expected page 99 to clamp to page 2, got %#v, %v", pageClamped, err)
	}
}

func TestBulkTransactionActionsUpdateAtomically(t *testing.T) {
	repo := newTestRepository(t)

	id1, id2, archivedID := uuid.New(), uuid.New(), uuid.New()
	saveTestTransaction(t, repo, models.Transaction{
		UUID: id1, Description: "Bill 1", AmountCents: 1000, Date: "2027-05-01",
		Category: "Fixed Expenses", IsPaid: false, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: id2, Description: "Bill 2", AmountCents: 2000, Date: "2027-05-02",
		Category: "Fixed Expenses", IsPaid: false, Active: true,
	})
	saveTestTransaction(t, repo, models.Transaction{
		UUID: archivedID, Description: "Old Bill", AmountCents: 3000, Date: "2027-05-03",
		Category: "Fixed Expenses", IsPaid: false, Active: false,
	})

	// Bulk reconcile deduplicates IDs, ignores archived rows, and marks matched active rows paid.
	reconciled, err := repo.BulkSetTransactionsReconciled([]string{id1.String(), id1.String(), id2.String(), archivedID.String()}, true)
	if err != nil || reconciled != 2 {
		t.Fatalf("expected 2 reconciled, got %d, %v", reconciled, err)
	}
	tx1, _ := repo.GetTransactionByID(id1.String())
	tx2, _ := repo.GetTransactionByID(id2.String())
	if !tx1.Reconciled || !tx1.IsPaid || !tx2.Reconciled || !tx2.IsPaid {
		t.Fatalf("expected both active rows paid and reconciled: %#v, %#v", tx1, tx2)
	}

	// Bulk mark pending clears reconciliation on both active rows.
	unpaid, err := repo.BulkSetTransactionsPaid([]string{id1.String(), id2.String()}, false)
	if err != nil || unpaid != 2 {
		t.Fatalf("expected 2 marked pending, got %d, %v", unpaid, err)
	}
	tx1, _ = repo.GetTransactionByID(id1.String())
	if tx1.IsPaid || tx1.Reconciled {
		t.Fatalf("expected pending and unreconciled after bulk mark pending: %#v", tx1)
	}

	// Bulk archive and bulk restore.
	archivedCount, err := repo.BulkSoftDeleteTransactions([]string{id1.String(), id2.String()})
	if err != nil || archivedCount != 2 {
		t.Fatalf("expected 2 archived, got %d, %v", archivedCount, err)
	}
	restoredCount, err := repo.BulkRestoreTransactions([]string{id1.String(), id2.String(), archivedID.String()})
	if err != nil || restoredCount != 3 {
		t.Fatalf("expected 3 restored, got %d, %v", restoredCount, err)
	}
}

func TestReorderCategoriesPersistsOrderAcrossQueriesAndBackupRestore(t *testing.T) {
	repo := newTestRepository(t)

	initial, err := repo.GetCategories()
	if err != nil || len(initial) != 3 {
		t.Fatalf("expected 3 default categories, got %#v, %v", initial, err)
	}
	byName := make(map[string]string, len(initial))
	for _, cat := range initial {
		byName[cat.Name] = cat.UUID
	}

	// Reorder to Variable Expenses, Incomes, Fixed Expenses.
	newOrder := []string{byName["Variable Expenses"], byName["Incomes"], byName["Fixed Expenses"]}
	if err := repo.ReorderCategories(newOrder); err != nil {
		t.Fatalf("reorder categories: %v", err)
	}

	reordered, err := repo.GetCategories()
	if err != nil || len(reordered) != 3 ||
		reordered[0].Name != "Variable Expenses" ||
		reordered[1].Name != "Incomes" ||
		reordered[2].Name != "Fixed Expenses" {
		t.Fatalf("unexpected order from GetCategories: %#v, %v", reordered, err)
	}

	metrics, err := repo.GetFinancialMetrics("2027-01-01", "2027-01-31")
	if err != nil || len(metrics.Categories) != 3 ||
		metrics.Categories[0].Name != "Variable Expenses" ||
		metrics.Categories[1].Name != "Incomes" ||
		metrics.Categories[2].Name != "Fixed Expenses" {
		t.Fatalf("unexpected order from GetFinancialMetrics: %#v, %v", metrics.Categories, err)
	}

	// Newly added category appends at the end.
	if err := repo.AddCategory("Travel", -1); err != nil {
		t.Fatalf("add Travel category: %v", err)
	}
	withTravel, err := repo.GetCategories()
	if err != nil || len(withTravel) != 4 || withTravel[3].Name != "Travel" {
		t.Fatalf("expected Travel at the end, got %#v, %v", withTravel, err)
	}

	// Reject incomplete, duplicate, or archived UUID lists.
	if err := repo.SoftDeleteCategory(byName["Fixed Expenses"]); err != nil {
		t.Fatalf("archive Fixed Expenses: %v", err)
	}
	if err := repo.ReorderCategories([]string{byName["Variable Expenses"]}); err == nil {
		t.Fatal("expected incomplete active list to fail")
	}
	if err := repo.ReorderCategories([]string{byName["Variable Expenses"], byName["Incomes"], byName["Fixed Expenses"]}); err == nil {
		t.Fatal("expected archived category in order list to fail")
	}

	// Backup and restore preserves custom sort order.
	backup, err := repo.BuildBackup(time.Now())
	if err != nil {
		t.Fatalf("build backup: %v", err)
	}
	restoredRepo := newTestRepository(t)
	if err := restoredRepo.RestoreBackup(backup); err != nil {
		t.Fatalf("restore backup: %v", err)
	}
	restoredActive, err := restoredRepo.GetCategories()
	if err != nil || len(restoredActive) != 3 ||
		restoredActive[0].Name != "Variable Expenses" ||
		restoredActive[1].Name != "Incomes" ||
		restoredActive[2].Name != "Travel" {
		t.Fatalf("expected custom column order preserved after backup restore, got %#v, %v", restoredActive, err)
	}

	// Legacy backups without sort_order preserve slice order on restore.
	for i := range backup.Categories {
		backup.Categories[i].SortOrder = 0
	}
	legacyRepo := newTestRepository(t)
	if err := legacyRepo.RestoreBackup(backup); err != nil {
		t.Fatalf("restore legacy backup: %v", err)
	}
	legacyActive, err := legacyRepo.GetCategories()
	if err != nil || len(legacyActive) != 3 ||
		legacyActive[0].Name != "Variable Expenses" ||
		legacyActive[1].Name != "Incomes" ||
		legacyActive[2].Name != "Travel" {
		t.Fatalf("expected legacy backup category slice order preserved, got %#v, %v", legacyActive, err)
	}
}

func TestLocalePersistenceAndBackupValidation(t *testing.T) {
	repo := newTestRepository(t)

	locale, err := repo.GetLocale()
	if err != nil || locale != "en-US" {
		t.Fatalf("expected default locale en-US, got %q, %v", locale, err)
	}
	if err := repo.SetLocale("fr-FR"); err == nil {
		t.Fatal("expected unsupported locale to be rejected")
	}
	if err := repo.SetLocale("pt-BR"); err != nil {
		t.Fatalf("set pt-BR locale: %v", err)
	}
	locale, err = repo.GetLocale()
	if err != nil || locale != "pt-BR" {
		t.Fatalf("expected stored locale pt-BR, got %q, %v", locale, err)
	}

	backup, err := repo.BuildBackup(time.Now())
	if err != nil {
		t.Fatalf("build backup with locale: %v", err)
	}
	restoredRepo := newTestRepository(t)
	if err := restoredRepo.RestoreBackup(backup); err != nil {
		t.Fatalf("restore backup with locale: %v", err)
	}
	restoredLocale, err := restoredRepo.GetLocale()
	if err != nil || restoredLocale != "pt-BR" {
		t.Fatalf("expected restored locale pt-BR, got %q, %v", restoredLocale, err)
	}

	for index := range backup.AppSettings {
		if backup.AppSettings[index].Key == localeSettingKey {
			backup.AppSettings[index].Value = "invalid-locale"
		}
	}
	if err := restoredRepo.RestoreBackup(backup); err == nil {
		t.Fatal("expected backup with unsupported locale to be rejected")
	}
}

func assertFloatEqual(t *testing.T, label string, got float64, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.000001 {
		t.Errorf("%s: expected %.10f, got %.10f", label, want, got)
	}
}

func assertInt64Equal(t *testing.T, label string, got int64, want int64) {
	t.Helper()
	if got != want {
		t.Errorf("%s: expected %d, got %d", label, want, got)
	}
}

func assertReportGroup(
	t *testing.T,
	groups []models.ReportGroup,
	name string,
	totalCents int64,
	paidCents int64,
	pendingCents int64,
	transactionCount int,
	percentage float64,
) {
	t.Helper()
	for _, group := range groups {
		if strings.EqualFold(group.Name, name) {
			assertInt64Equal(t, name+" total", group.TotalAmountCents, totalCents)
			assertInt64Equal(t, name+" paid", group.PaidAmountCents, paidCents)
			assertInt64Equal(t, name+" pending", group.PendingAmountCents, pendingCents)
			if group.TransactionCount != transactionCount {
				t.Errorf("%s: expected %d transactions, got %d", name, transactionCount, group.TransactionCount)
			}
			assertFloatEqual(t, name+" percentage", group.PercentageOfExpenses, percentage)
			return
		}
	}
	t.Errorf("expected report group %q in %#v", name, groups)
}
