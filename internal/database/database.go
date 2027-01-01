package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"prisma/internal/models"
	"prisma/internal/statement"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type Repository struct {
	db *sql.DB
}

const transactionColumns = `uuid, description, amount_cents, date, category, subcategory,
	payment_method, installments, tags, is_paid, reconciled, reserve_source, active`

const (
	notificationsEnabledSettingKey = "notifications_enabled"
	currencyCodeSettingKey         = "currency_code"
	localeSettingKey               = "locale"
)

var supportedLocales = map[string]bool{
	"en-US": true,
	"pt-BR": true,
}

var supportedCurrencyCodes = map[string]bool{
	"AUD": true,
	"BRL": true,
	"CAD": true,
	"EUR": true,
	"GBP": true,
	"JPY": true,
	"USD": true,
}

type columnMigration struct {
	name       string
	definition string
}

var transactionColumnMigrations = []columnMigration{
	{name: "subcategory", definition: "TEXT DEFAULT ''"},
	{name: "payment_method", definition: "TEXT DEFAULT ''"},
	{name: "installments", definition: "TEXT DEFAULT ''"},
	{name: "tags", definition: "TEXT DEFAULT ''"},
	{name: "is_paid", definition: "INTEGER NOT NULL DEFAULT 1"},
	{name: "reconciled", definition: "INTEGER NOT NULL DEFAULT 0"},
	{name: "import_fingerprint", definition: "TEXT NOT NULL DEFAULT ''"},
	{name: "recurrence_id", definition: "TEXT NOT NULL DEFAULT ''"},
	{name: "occurrence_date", definition: "TEXT NOT NULL DEFAULT ''"},
	{name: "installment_group", definition: "TEXT NOT NULL DEFAULT ''"},
	{name: "notified_at", definition: "TEXT DEFAULT ''"},
	{name: "reserve_source", definition: "TEXT NOT NULL DEFAULT ''"},
}

// getDatabasePath returns a safe location for the Prisma database.
func getDatabasePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not find the user configuration directory: %w", err)
	}

	// On Windows, this resolves to .../AppData/Roaming/Prisma/.
	appDataDir := filepath.Join(configDir, "Prisma")

	// Ensure that the application data directory exists.
	if err = os.MkdirAll(appDataDir, 0755); err != nil {
		return "", fmt.Errorf("could not create the application data directory: %w", err)
	}

	// Return the complete path to the database file.
	return filepath.Join(appDataDir, "prisma.db"), nil
}

func NewRepository() (*Repository, error) {
	dbPath, err := getDatabasePath()
	if err != nil {
		return nil, err
	}

	// sql.Open creates prisma.db when it does not exist.
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("could not open the database: %w", err)
	}

	// Create the repository before applying schema migrations.
	repo := &Repository{db: db}
	if err = repo.initTables(); err != nil {
		db.Close()
		return nil, fmt.Errorf("could not initialize database tables: %w", err)
	}

	fmt.Println("Database initialized successfully at:", dbPath)
	return repo, nil
}

// initTables creates and migrates the database schema.
func (r *Repository) initTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS transactions (
			uuid TEXT PRIMARY KEY,
			description TEXT NOT NULL,
			amount_cents INTEGER NOT NULL,
			date TEXT NOT NULL,
			category TEXT NOT NULL,
			subcategory TEXT DEFAULT '',
			payment_method TEXT DEFAULT '',
			installments TEXT DEFAULT '',
			tags TEXT DEFAULT '',
			is_paid INTEGER NOT NULL DEFAULT 1,
			reconciled INTEGER NOT NULL DEFAULT 0,
			import_fingerprint TEXT NOT NULL DEFAULT '',
			recurrence_id TEXT NOT NULL DEFAULT '',
			occurrence_date TEXT NOT NULL DEFAULT '',
			installment_group TEXT NOT NULL DEFAULT '',
			notified_at TEXT DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1
		);
	`

	_, err := r.db.Exec(query)
	if err != nil {
		return err
	}

	// Create setting tables
	settingsQueries := []string{
		`CREATE TABLE IF NOT EXISTS subcategories (uuid TEXT PRIMARY KEY, name TEXT UNIQUE NOT NULL, active INTEGER NOT NULL DEFAULT 1);`,
		`CREATE TABLE IF NOT EXISTS payment_methods (uuid TEXT PRIMARY KEY, name TEXT UNIQUE NOT NULL, active INTEGER NOT NULL DEFAULT 1);`,
		`CREATE TABLE IF NOT EXISTS tags (uuid TEXT PRIMARY KEY, name TEXT UNIQUE NOT NULL, active INTEGER NOT NULL DEFAULT 1);`,
		`CREATE TABLE IF NOT EXISTS categories (uuid TEXT PRIMARY KEY, name TEXT UNIQUE NOT NULL, type INTEGER NOT NULL, active INTEGER NOT NULL DEFAULT 1, sort_order INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE IF NOT EXISTS app_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS recurring_schedules (
			uuid TEXT PRIMARY KEY, description TEXT NOT NULL, amount_cents INTEGER NOT NULL,
			start_date TEXT NOT NULL, end_date TEXT NOT NULL DEFAULT '', frequency TEXT NOT NULL,
			category TEXT NOT NULL, subcategory TEXT NOT NULL DEFAULT '',
			payment_method TEXT NOT NULL DEFAULT '', tags TEXT NOT NULL DEFAULT '',
			is_paid INTEGER NOT NULL DEFAULT 0, active INTEGER NOT NULL DEFAULT 1,
			generate_from TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS budgets (
			uuid TEXT PRIMARY KEY, month TEXT NOT NULL, category TEXT NOT NULL,
			limit_cents INTEGER NOT NULL, UNIQUE(month, category)
		);`,
	}
	for _, q := range settingsQueries {
		if _, err := r.db.Exec(q); err != nil {
			return err
		}
	}
	var hasGenerationStart bool
	if err := r.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('recurring_schedules') WHERE name = 'generate_from');`).Scan(&hasGenerationStart); err != nil {
		return fmt.Errorf("error inspecting recurring schedule schema: %w", err)
	}
	if !hasGenerationStart {
		if _, err := r.db.Exec(`ALTER TABLE recurring_schedules ADD COLUMN generate_from TEXT NOT NULL DEFAULT '';`); err != nil {
			return fmt.Errorf("error adding recurring generation start date: %w", err)
		}
	}
	var hasCategorySortOrder bool
	if err := r.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('categories') WHERE name = 'sort_order');`).Scan(&hasCategorySortOrder); err != nil {
		return fmt.Errorf("error inspecting categories schema: %w", err)
	}
	if !hasCategorySortOrder {
		if _, err := r.db.Exec(`ALTER TABLE categories ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;`); err != nil {
			return fmt.Errorf("error adding categories.sort_order: %w", err)
		}
		if _, err := r.db.Exec(`
			UPDATE categories
			SET sort_order = (SELECT COUNT(*) FROM categories c2 WHERE c2.rowid <= categories.rowid) - 1;
		`); err != nil {
			return fmt.Errorf("error initializing categories.sort_order: %w", err)
		}
	}

	if err := r.ensureTransactionColumns(); err != nil {
		return err
	}
	if err := r.migrateTransactionAmounts(); err != nil {
		return err
	}
	if _, err := r.db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_transactions_import_fingerprint
		ON transactions(import_fingerprint)
		WHERE import_fingerprint != '';
	`); err != nil {
		return fmt.Errorf("error creating statement import index: %w", err)
	}
	if _, err := r.db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_transactions_recurrence_occurrence
		ON transactions(recurrence_id, occurrence_date)
		WHERE recurrence_id != '';
	`); err != nil {
		return fmt.Errorf("error creating recurring occurrence index: %w", err)
	}

	// Seed default categories if none exist
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM categories").Scan(&count); err != nil {
		return fmt.Errorf("error counting categories: %w", err)
	}
	if count == 0 {
		seedQuery := "INSERT INTO categories (uuid, name, type, active, sort_order) VALUES (?, 'Incomes', 1, 1, 0), (?, 'Fixed Expenses', -1, 1, 1), (?, 'Variable Expenses', -1, 1, 2)"
		if _, err := r.db.Exec(seedQuery, uuid.New().String(), uuid.New().String(), uuid.New().String()); err != nil {
			return fmt.Errorf("error seeding default categories: %w", err)
		}
	}

	if _, err := r.db.Exec(
		"INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING;",
		notificationsEnabledSettingKey,
		strconv.FormatBool(true),
	); err != nil {
		return fmt.Errorf("error seeding notification settings: %w", err)
	}
	if _, err := r.db.Exec(
		"INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING;",
		currencyCodeSettingKey,
		"USD",
	); err != nil {
		return fmt.Errorf("error seeding currency settings: %w", err)
	}

	if err := r.initReserveTables(); err != nil {
		return err
	}

	return nil
}

// GetFinancialMetrics calculates income and expense totals for an inclusive date range.
func (r *Repository) GetFinancialMetrics(startDate string, endDate string) (models.FinancialMetrics, error) {
	metrics := models.FinancialMetrics{Categories: []models.CategoryMetric{}}

	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return metrics, fmt.Errorf("invalid start date %q: %w", startDate, err)
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return metrics, fmt.Errorf("invalid end date %q: %w", endDate, err)
	}
	if start.After(end) {
		return metrics, fmt.Errorf("start date must not be after end date")
	}

	rows, err := r.db.Query(`
		SELECT c.name,
		       c.type,
		       COALESCE(SUM(t.amount_cents), 0),
		       COALESCE(SUM(CASE WHEN t.is_paid = 1 THEN t.amount_cents ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN t.is_paid = 0 THEN t.amount_cents ELSE 0 END), 0)
		FROM categories c
		LEFT JOIN transactions t
		       ON t.category = c.name
		      AND t.active = 1
		      AND t.date BETWEEN ? AND ?
		WHERE c.active = 1
		GROUP BY c.uuid, c.name, c.type, c.sort_order, c.rowid
		ORDER BY c.sort_order ASC, c.rowid ASC;
	`, startDate, endDate)
	if err != nil {
		return metrics, fmt.Errorf("error calculating financial metrics: %w", err)
	}
	defer rows.Close()

	var expectedIncomeCents int64
	var expectedExpensesCents int64
	for rows.Next() {
		var category models.CategoryMetric
		if err := rows.Scan(
			&category.Name,
			&category.Type,
			&category.TotalAmountCents,
			&category.PaidAmountCents,
			&category.PendingAmountCents,
		); err != nil {
			return metrics, fmt.Errorf("error scanning financial metrics: %w", err)
		}

		metrics.Categories = append(metrics.Categories, category)
		switch category.Type {
		case 1:
			expectedIncomeCents += category.TotalAmountCents
			metrics.ReceivedIncomeCents += category.PaidAmountCents
		case -1:
			expectedExpensesCents += category.TotalAmountCents
			metrics.PaidExpensesCents += category.PaidAmountCents
			metrics.PendingExpensesCents += category.PendingAmountCents
		}
	}
	if err := rows.Err(); err != nil {
		return metrics, fmt.Errorf("error iterating financial metrics: %w", err)
	}

	if err := r.db.QueryRow(`
		SELECT COALESCE(SUM(amount_cents), 0)
		FROM reserve_movements
		WHERE type IN ('income_transfer', 'month_close', 'month_close_adjustment')
		  AND date BETWEEN ? AND ?;
	`, startDate, endDate).Scan(&metrics.ReserveAllocatedCents); err != nil {
		return metrics, fmt.Errorf("error calculating reserve allocations: %w", err)
	}

	if err := r.db.QueryRow(`
		SELECT COALESCE(SUM(t.amount_cents), 0)
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1
		  AND t.is_paid = 1
		  AND c.active = 1
		  AND c.type = 1
		  AND COALESCE(t.reserve_source, '') != ''
		  AND t.date BETWEEN ? AND ?;
	`, startDate, endDate).Scan(&metrics.ReserveWithdrawnCents); err != nil {
		return metrics, fmt.Errorf("error calculating reserve withdrawals: %w", err)
	}

	metrics.ActualBalanceCents = metrics.ReceivedIncomeCents - metrics.PaidExpensesCents - metrics.ReserveAllocatedCents
	metrics.ExpectedBalanceCents = expectedIncomeCents - expectedExpensesCents - metrics.ReserveAllocatedCents
	metrics.HasReceivedIncome = metrics.ReceivedIncomeCents > 0
	if metrics.HasReceivedIncome {
		metrics.IncomeSpentPercentage = float64(metrics.PaidExpensesCents) / float64(metrics.ReceivedIncomeCents) * 100
	}

	return metrics, nil
}

// GetSpendingReport groups active expenses for an inclusive date range.
func (r *Repository) GetSpendingReport(startDate string, endDate string) (models.SpendingReport, error) {
	return r.getTransactionReport(startDate, endDate, -1)
}

// GetIncomeReport groups active income for an inclusive date range.
func (r *Repository) GetIncomeReport(startDate string, endDate string) (models.SpendingReport, error) {
	return r.getTransactionReport(startDate, endDate, 1)
}

func (r *Repository) getTransactionReport(startDate string, endDate string, categoryType int) (models.SpendingReport, error) {
	report := models.SpendingReport{
		StartDate:       startDate,
		EndDate:         endDate,
		ByCategory:      []models.ReportGroup{},
		BySubcategory:   []models.ReportGroup{},
		ByPaymentMethod: []models.ReportGroup{},
		ByTag:           []models.ReportGroup{},
	}

	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return report, fmt.Errorf("invalid start date %q: %w", startDate, err)
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return report, fmt.Errorf("invalid end date %q: %w", endDate, err)
	}
	if start.After(end) {
		return report, fmt.Errorf("start date must not be after end date")
	}

	rows, err := r.db.Query(`
		SELECT t.amount_cents, t.is_paid, t.category, t.subcategory,
		       t.payment_method, t.tags
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1
		  AND c.type = ?
		  AND (? = -1 OR COALESCE(t.reserve_source, '') = '')
		  AND t.date BETWEEN ? AND ?;
	`, categoryType, categoryType, startDate, endDate)
	if err != nil {
		return report, fmt.Errorf("error calculating transaction report: %w", err)
	}
	defer rows.Close()

	categoryGroups := make(map[string]*models.ReportGroup)
	subcategoryGroups := make(map[string]*models.ReportGroup)
	paymentMethodGroups := make(map[string]*models.ReportGroup)
	tagGroups := make(map[string]*models.ReportGroup)

	for rows.Next() {
		var (
			amountCents   int64
			isPaid        bool
			category      string
			subcategory   string
			paymentMethod string
			tags          string
		)
		if err := rows.Scan(&amountCents, &isPaid, &category, &subcategory, &paymentMethod, &tags); err != nil {
			return report, fmt.Errorf("error scanning transaction report: %w", err)
		}

		if report.TotalExpensesCents, err = addReportCents(report.TotalExpensesCents, amountCents); err != nil {
			return report, err
		}
		if isPaid {
			if report.PaidExpensesCents, err = addReportCents(report.PaidExpensesCents, amountCents); err != nil {
				return report, err
			}
		} else if report.PendingExpensesCents, err = addReportCents(report.PendingExpensesCents, amountCents); err != nil {
			return report, err
		}
		report.TransactionCount++

		if err := addReportTransaction(categoryGroups, reportLabel(category, "Uncategorized"), amountCents, isPaid); err != nil {
			return report, err
		}
		if err := addReportTransaction(subcategoryGroups, reportLabel(subcategory, "Unspecified"), amountCents, isPaid); err != nil {
			return report, err
		}
		if err := addReportTransaction(paymentMethodGroups, reportLabel(paymentMethod, "Unspecified"), amountCents, isPaid); err != nil {
			return report, err
		}

		transactionTags := uniqueReportTags(tags)
		if len(transactionTags) == 0 {
			transactionTags = []string{"Untagged"}
		}
		for _, tag := range transactionTags {
			if err := addReportTransaction(tagGroups, tag, amountCents, isPaid); err != nil {
				return report, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return report, fmt.Errorf("error iterating transaction report: %w", err)
	}

	report.ByCategory = finalizeReportGroups(categoryGroups, report.TotalExpensesCents)
	report.BySubcategory = finalizeReportGroups(subcategoryGroups, report.TotalExpensesCents)
	report.ByPaymentMethod = finalizeReportGroups(paymentMethodGroups, report.TotalExpensesCents)
	report.ByTag = finalizeReportGroups(tagGroups, report.TotalExpensesCents)
	return report, nil
}

// GetCashFlowReport summarizes active income and expenses across an inclusive date range and per month.
func (r *Repository) GetCashFlowReport(startDate string, endDate string) (models.CashFlowReport, error) {
	report := models.CashFlowReport{
		StartDate: startDate,
		EndDate:   endDate,
		Months:    []models.MonthlyCashFlow{},
	}

	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return report, fmt.Errorf("invalid start date %q: %w", startDate, err)
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return report, fmt.Errorf("invalid end date %q: %w", endDate, err)
	}
	if start.After(end) {
		return report, fmt.Errorf("start date must not be after end date")
	}

	monthCursor := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	endMonth := time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthIndex := make(map[string]int)
	for !monthCursor.After(endMonth) {
		key := monthCursor.Format("2006-01")
		monthIndex[key] = len(report.Months)
		report.Months = append(report.Months, models.MonthlyCashFlow{Month: key})
		monthCursor = monthCursor.AddDate(0, 1, 0)
	}

	rows, err := r.db.Query(`
		SELECT substr(t.date, 1, 7), c.type, t.amount_cents, t.is_paid
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1
		  AND c.type IN (1, -1)
		  AND t.date BETWEEN ? AND ?;
	`, startDate, endDate)
	if err != nil {
		return report, fmt.Errorf("error calculating cash flow report: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			monthKey     string
			categoryType int
			amountCents  int64
			isPaid       bool
		)
		if err := rows.Scan(&monthKey, &categoryType, &amountCents, &isPaid); err != nil {
			return report, fmt.Errorf("error scanning cash flow report: %w", err)
		}
		idx, ok := monthIndex[monthKey]
		if !ok {
			continue
		}
		bucket := &report.Months[idx]
		switch categoryType {
		case 1:
			if bucket.TotalIncomeCents, err = addReportCents(bucket.TotalIncomeCents, amountCents); err != nil {
				return report, err
			}
			if report.TotalIncomeCents, err = addReportCents(report.TotalIncomeCents, amountCents); err != nil {
				return report, err
			}
			if isPaid {
				if bucket.ReceivedIncomeCents, err = addReportCents(bucket.ReceivedIncomeCents, amountCents); err != nil {
					return report, err
				}
				if report.ReceivedIncomeCents, err = addReportCents(report.ReceivedIncomeCents, amountCents); err != nil {
					return report, err
				}
			} else {
				if bucket.PendingIncomeCents, err = addReportCents(bucket.PendingIncomeCents, amountCents); err != nil {
					return report, err
				}
				if report.PendingIncomeCents, err = addReportCents(report.PendingIncomeCents, amountCents); err != nil {
					return report, err
				}
			}
		case -1:
			if bucket.TotalExpensesCents, err = addReportCents(bucket.TotalExpensesCents, amountCents); err != nil {
				return report, err
			}
			if report.TotalExpensesCents, err = addReportCents(report.TotalExpensesCents, amountCents); err != nil {
				return report, err
			}
			if isPaid {
				if bucket.PaidExpensesCents, err = addReportCents(bucket.PaidExpensesCents, amountCents); err != nil {
					return report, err
				}
				if report.PaidExpensesCents, err = addReportCents(report.PaidExpensesCents, amountCents); err != nil {
					return report, err
				}
			} else {
				if bucket.PendingExpensesCents, err = addReportCents(bucket.PendingExpensesCents, amountCents); err != nil {
					return report, err
				}
				if report.PendingExpensesCents, err = addReportCents(report.PendingExpensesCents, amountCents); err != nil {
					return report, err
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return report, fmt.Errorf("error iterating cash flow report: %w", err)
	}

	for index := range report.Months {
		m := &report.Months[index]
		m.ActualBalanceCents = m.ReceivedIncomeCents - m.PaidExpensesCents
		m.ExpectedBalanceCents = m.TotalIncomeCents - m.TotalExpensesCents
	}
	report.ActualBalanceCents = report.ReceivedIncomeCents - report.PaidExpensesCents
	report.ExpectedBalanceCents = report.TotalIncomeCents - report.TotalExpensesCents
	report.HasIncome = report.TotalIncomeCents > 0
	if report.HasIncome {
		report.SavingsRate = float64(report.ExpectedBalanceCents) / float64(report.TotalIncomeCents) * 100
	}
	return report, nil
}

func addReportCents(current int64, amount int64) (int64, error) {
	if amount > 0 && current > models.MaxSafeAmountCents-amount {
		return 0, fmt.Errorf("spending report total exceeds the maximum exact supported value")
	}
	if amount < 0 && current < -models.MaxSafeAmountCents-amount {
		return 0, fmt.Errorf("spending report total exceeds the maximum exact supported value")
	}
	return current + amount, nil
}

func addReportTransaction(groups map[string]*models.ReportGroup, name string, amountCents int64, isPaid bool) error {
	key := strings.ToLower(name)
	group, exists := groups[key]
	if !exists {
		group = &models.ReportGroup{Name: name}
		groups[key] = group
	}

	var err error
	group.TotalAmountCents, err = addReportCents(group.TotalAmountCents, amountCents)
	if err != nil {
		return err
	}
	if isPaid {
		group.PaidAmountCents, err = addReportCents(group.PaidAmountCents, amountCents)
	} else {
		group.PendingAmountCents, err = addReportCents(group.PendingAmountCents, amountCents)
	}
	if err != nil {
		return err
	}
	group.TransactionCount++
	return nil
}

func reportLabel(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func uniqueReportTags(tags string) []string {
	uniqueTags := make([]string, 0)
	seen := make(map[string]bool)
	for _, tag := range strings.Split(tags, ",") {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag == "" || seen[key] {
			continue
		}
		seen[key] = true
		uniqueTags = append(uniqueTags, tag)
	}
	return uniqueTags
}

func finalizeReportGroups(groups map[string]*models.ReportGroup, totalExpensesCents int64) []models.ReportGroup {
	result := make([]models.ReportGroup, 0, len(groups))
	for _, group := range groups {
		if totalExpensesCents != 0 {
			group.PercentageOfExpenses = float64(group.TotalAmountCents) / float64(totalExpensesCents) * 100
		}
		result = append(result, *group)
	}
	sort.Slice(result, func(i int, j int) bool {
		if result[i].TotalAmountCents == result[j].TotalAmountCents {
			return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
		}
		return result[i].TotalAmountCents > result[j].TotalAmountCents
	})
	return result
}

// ensureTransactionColumns migrates older databases without relying on ignored
// duplicate-column errors. Any unexpected migration failure is returned to the caller.
func (r *Repository) ensureTransactionColumns() error {
	rows, err := r.db.Query("PRAGMA table_info(transactions);")
	if err != nil {
		return fmt.Errorf("error reading transactions schema: %w", err)
	}

	existingColumns := make(map[string]bool)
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
			return fmt.Errorf("error scanning transactions schema: %w", err)
		}
		existingColumns[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("error iterating transactions schema: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("error closing transactions schema query: %w", err)
	}

	for _, migration := range transactionColumnMigrations {
		if existingColumns[migration.name] {
			continue
		}

		query := fmt.Sprintf("ALTER TABLE transactions ADD COLUMN %s %s;", migration.name, migration.definition)
		if _, err := r.db.Exec(query); err != nil {
			return fmt.Errorf("error adding transactions.%s: %w", migration.name, err)
		}
	}

	return nil
}

// migrateTransactionAmounts replaces the legacy floating-point amount column
// with integer cents while preserving every transaction and its metadata.
func (r *Repository) migrateTransactionAmounts() error {
	columns, err := r.getTransactionColumns()
	if err != nil {
		return err
	}
	if columns["amount_cents"] && !columns["amount"] {
		return nil
	}
	if !columns["amount"] {
		return fmt.Errorf("transactions table has neither amount nor amount_cents")
	}

	amountExpression := "CAST(ROUND(amount * 100.0) AS INTEGER)"
	if columns["amount_cents"] {
		amountExpression = "COALESCE(amount_cents, CAST(ROUND(amount * 100.0) AS INTEGER))"
	}

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting amount migration: %w", err)
	}
	defer tx.Rollback()

	var originalCount int
	if err := tx.QueryRow("SELECT COUNT(*) FROM transactions;").Scan(&originalCount); err != nil {
		return fmt.Errorf("error counting transactions before amount migration: %w", err)
	}
	if _, err := tx.Exec("DROP TABLE IF EXISTS transactions_amount_migration;"); err != nil {
		return fmt.Errorf("error clearing stale amount migration table: %w", err)
	}
	if _, err := tx.Exec(`
		CREATE TABLE transactions_amount_migration (
			uuid TEXT PRIMARY KEY,
			description TEXT NOT NULL,
			amount_cents INTEGER NOT NULL,
			date TEXT NOT NULL,
			category TEXT NOT NULL,
			subcategory TEXT DEFAULT '',
			payment_method TEXT DEFAULT '',
			installments TEXT DEFAULT '',
			tags TEXT DEFAULT '',
			is_paid INTEGER NOT NULL DEFAULT 1,
			reconciled INTEGER NOT NULL DEFAULT 0,
			import_fingerprint TEXT NOT NULL DEFAULT '',
			recurrence_id TEXT NOT NULL DEFAULT '',
			occurrence_date TEXT NOT NULL DEFAULT '',
			installment_group TEXT NOT NULL DEFAULT '',
			notified_at TEXT DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1
		);
	`); err != nil {
		return fmt.Errorf("error creating amount migration table: %w", err)
	}

	copyQuery := fmt.Sprintf(`
		INSERT INTO transactions_amount_migration (
			uuid, description, amount_cents, date, category, subcategory,
			payment_method, installments, tags, is_paid, reconciled,
			import_fingerprint, recurrence_id, occurrence_date,
			installment_group, notified_at, active
		)
		SELECT uuid, description, %s, date, category, subcategory,
		       payment_method, installments, tags, is_paid, reconciled,
		       import_fingerprint, recurrence_id, occurrence_date,
		       installment_group, notified_at, active
		FROM transactions;
	`, amountExpression)
	if _, err := tx.Exec(copyQuery); err != nil {
		return fmt.Errorf("error copying transactions during amount migration: %w", err)
	}

	var migratedCount int
	if err := tx.QueryRow("SELECT COUNT(*) FROM transactions_amount_migration;").Scan(&migratedCount); err != nil {
		return fmt.Errorf("error counting migrated transactions: %w", err)
	}
	if migratedCount != originalCount {
		return fmt.Errorf("amount migration count mismatch: expected %d transactions, copied %d", originalCount, migratedCount)
	}
	var unsafeAmountCount int
	if err := tx.QueryRow(
		"SELECT COUNT(*) FROM transactions_amount_migration WHERE amount_cents > ? OR amount_cents < ?;",
		models.MaxSafeAmountCents,
		-models.MaxSafeAmountCents,
	).Scan(&unsafeAmountCount); err != nil {
		return fmt.Errorf("error validating migrated transaction amounts: %w", err)
	}
	if unsafeAmountCount != 0 {
		return fmt.Errorf("amount migration found %d values outside the exact supported range", unsafeAmountCount)
	}

	if _, err := tx.Exec("DROP TABLE transactions;"); err != nil {
		return fmt.Errorf("error replacing legacy transactions table: %w", err)
	}
	if _, err := tx.Exec("ALTER TABLE transactions_amount_migration RENAME TO transactions;"); err != nil {
		return fmt.Errorf("error finalizing amount migration: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing amount migration: %w", err)
	}
	return nil
}

func (r *Repository) getTransactionColumns() (map[string]bool, error) {
	rows, err := r.db.Query("PRAGMA table_info(transactions);")
	if err != nil {
		return nil, fmt.Errorf("error reading transactions schema: %w", err)
	}
	defer rows.Close()

	columns := make(map[string]bool)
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
			return nil, fmt.Errorf("error scanning transactions schema: %w", err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating transactions schema: %w", err)
	}
	return columns, nil
}

// Receives transaction data and saves it to the database
func (r *Repository) SaveTransaction(t models.Transaction) error {
	if err := validateAmountCents(t.AmountCents); err != nil {
		return err
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting transaction insert: %w", err)
	}
	defer tx.Rollback()

	query := `
		INSERT INTO transactions (uuid, description, amount_cents, date, category, subcategory, payment_method, installments, tags, is_paid, reconciled, reserve_source, active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err = tx.Exec(query, t.UUID, t.Description, t.AmountCents, t.Date, t.Category, t.Subcategory, t.PaymentMethod, t.Installments, t.Tags, t.IsPaid, t.Reconciled, t.ReserveSource, t.Active)
	if err != nil {
		return fmt.Errorf("error inserting transaction: %w", err)
	}

	if _, err := reconcileClosedMonthTx(tx, monthFromDate(t.Date), t.Description, time.Now()); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing transaction insert: %w", err)
	}

	return nil
}

// UpdateTransaction updates an active transaction and resets its reminder state.
func (r *Repository) UpdateTransaction(t models.Transaction) error {
	if err := validateAmountCents(t.AmountCents); err != nil {
		return err
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting transaction update: %w", err)
	}
	defer tx.Rollback()

	var oldAmount int64
	var oldDate, reserveSource string
	err = tx.QueryRow(
		"SELECT amount_cents, date, COALESCE(reserve_source, '') FROM transactions WHERE uuid = ? AND active = 1;",
		t.UUID,
	).Scan(&oldAmount, &oldDate, &reserveSource)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no active transaction found with UUID: %s", t.UUID)
	}
	if err != nil {
		return fmt.Errorf("error loading transaction for update: %w", err)
	}

	if reserveSource != "" && oldAmount != t.AmountCents {
		deltaReserve := oldAmount - t.AmountCents
		if err := adjustReserveForWithdrawalMutationTx(
			tx, reserveSource, deltaReserve, t.Date, t.UUID.String(),
			fmt.Sprintf("Edited withdrawal: %s", t.Description), time.Now(),
		); err != nil {
			return err
		}
	}

	query := `
		UPDATE transactions
		SET description = :description,
		    amount_cents = :amount_cents,
		    date = :date,
		    category = :category,
		    subcategory = :subcategory,
		    payment_method = :payment_method,
		    installments = :installments,
		    tags = :tags,
		    is_paid = :is_paid,
		    reconciled = CASE
		        WHEN is_paid = :is_paid AND amount_cents = :amount_cents AND date = :date
		         AND (category = :category OR
		              (SELECT type FROM categories WHERE name = transactions.category) =
		              (SELECT type FROM categories WHERE name = :category))
		        THEN reconciled ELSE 0 END,
		    notified_at = ''
		WHERE uuid = :uuid AND active = 1;
	`

	result, err := tx.Exec(
		query,
		sql.Named("description", t.Description),
		sql.Named("amount_cents", t.AmountCents),
		sql.Named("date", t.Date),
		sql.Named("category", t.Category),
		sql.Named("subcategory", t.Subcategory),
		sql.Named("payment_method", t.PaymentMethod),
		sql.Named("installments", t.Installments),
		sql.Named("tags", t.Tags),
		sql.Named("is_paid", t.IsPaid),
		sql.Named("uuid", t.UUID),
	)
	if err != nil {
		return fmt.Errorf("error updating transaction: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("error verifying updated transaction: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("no active transaction found with UUID: %s", t.UUID)
	}

	now := time.Now()
	oldMonth := monthFromDate(oldDate)
	newMonth := monthFromDate(t.Date)
	if _, err := reconcileClosedMonthTx(tx, oldMonth, t.Description, now); err != nil {
		return err
	}
	if newMonth != oldMonth {
		if _, err := reconcileClosedMonthTx(tx, newMonth, t.Description, now); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func validateAmountCents(amountCents int64) error {
	if amountCents <= 0 {
		return fmt.Errorf("transaction amount must be greater than zero")
	}
	if amountCents > models.MaxSafeAmountCents {
		return fmt.Errorf("transaction amount exceeds the maximum exact supported value")
	}
	return nil
}

// Executes a "soft delete" by updating the 'active' field to 0 (false)
func (r *Repository) SoftDeleteTransaction(id string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting soft delete: %w", err)
	}
	defer tx.Rollback()

	var amountCents int64
	var date, desc, reserveSource string
	var active bool
	err = tx.QueryRow(
		"SELECT amount_cents, date, description, COALESCE(reserve_source, ''), active FROM transactions WHERE uuid = ?;",
		id,
	).Scan(&amountCents, &date, &desc, &reserveSource, &active)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no transaction found with the provided UUID: %s", id)
	}
	if err != nil {
		return fmt.Errorf("error inspecting transaction for archive: %w", err)
	}

	if _, err := tx.Exec("UPDATE transactions SET active = 0 WHERE uuid = ?;", id); err != nil {
		return fmt.Errorf("error executing soft delete: %w", err)
	}

	now := time.Now()
	if active && reserveSource != "" {
		if err := adjustReserveForWithdrawalMutationTx(
			tx, reserveSource, amountCents, date, id,
			fmt.Sprintf("Archived withdrawal: %s", desc), now,
		); err != nil {
			return err
		}
	}
	if active {
		if _, err := reconcileClosedMonthTx(tx, monthFromDate(date), fmt.Sprintf("Archived %s", desc), now); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// RestoreTransaction makes an archived transaction active again.
func (r *Repository) RestoreTransaction(id string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting transaction restore: %w", err)
	}
	defer tx.Rollback()

	var amountCents int64
	var date, desc, reserveSource string
	err = tx.QueryRow(
		"SELECT amount_cents, date, description, COALESCE(reserve_source, '') FROM transactions WHERE uuid = ? AND active = 0;",
		id,
	).Scan(&amountCents, &date, &desc, &reserveSource)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no archived transaction found with UUID: %s", id)
	}
	if err != nil {
		return fmt.Errorf("error loading archived transaction: %w", err)
	}

	now := time.Now()
	if reserveSource != "" {
		if err := adjustReserveForWithdrawalMutationTx(
			tx, reserveSource, -amountCents, date, id,
			fmt.Sprintf("Restored withdrawal: %s", desc), now,
		); err != nil {
			return err
		}
	}

	if _, err := tx.Exec("UPDATE transactions SET active = 1, notified_at = '' WHERE uuid = ? AND active = 0;", id); err != nil {
		return fmt.Errorf("error restoring transaction: %w", err)
	}

	if _, err := reconcileClosedMonthTx(tx, monthFromDate(date), fmt.Sprintf("Restored %s", desc), now); err != nil {
		return err
	}

	return tx.Commit()
}

// SetTransactionPaid updates the payment state of an active transaction.
// Marking a transaction as pending clears its reconciliation state because
// an unpaid transaction cannot remain reconciled with a bank statement.
func (r *Repository) SetTransactionPaid(transactionUUID string, isPaid bool) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting payment state update: %w", err)
	}
	defer tx.Rollback()

	var date, desc string
	err = tx.QueryRow("SELECT date, description FROM transactions WHERE uuid = ? AND active = 1;", transactionUUID).Scan(&date, &desc)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no active transaction found with UUID: %s", transactionUUID)
	}
	if err != nil {
		return fmt.Errorf("error loading transaction: %w", err)
	}

	if _, err := tx.Exec(
		`UPDATE transactions
		 SET is_paid = ?,
		     reconciled = CASE WHEN ? = 0 THEN 0 ELSE reconciled END,
		     notified_at = ''
		 WHERE uuid = ? AND active = 1;`,
		isPaid,
		isPaid,
		transactionUUID,
	); err != nil {
		return fmt.Errorf("error updating payment state: %w", err)
	}

	if _, err := reconcileClosedMonthTx(tx, monthFromDate(date), desc, time.Now()); err != nil {
		return err
	}

	return tx.Commit()
}

// SetTransactionReconciled updates the statement reconciliation state.
func (r *Repository) SetTransactionReconciled(transactionUUID string, reconciled bool) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting reconciliation state update: %w", err)
	}
	defer tx.Rollback()

	var date, desc string
	err = tx.QueryRow("SELECT date, description FROM transactions WHERE uuid = ? AND active = 1;", transactionUUID).Scan(&date, &desc)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no active transaction found with UUID: %s", transactionUUID)
	}
	if err != nil {
		return fmt.Errorf("error loading transaction: %w", err)
	}

	if _, err := tx.Exec(
		`UPDATE transactions
		 SET reconciled = ?,
		     is_paid = CASE WHEN ? = 1 THEN 1 ELSE is_paid END,
		     notified_at = CASE WHEN ? = 1 THEN '' ELSE notified_at END
		 WHERE uuid = ? AND active = 1;`,
		reconciled,
		reconciled,
		reconciled,
		transactionUUID,
	); err != nil {
		return fmt.Errorf("error updating reconciliation state: %w", err)
	}

	if _, err := reconcileClosedMonthTx(tx, monthFromDate(date), desc, time.Now()); err != nil {
		return err
	}

	return tx.Commit()
}

// BulkSetTransactionsPaid updates the payment state for multiple active transactions atomically.
func (r *Repository) BulkSetTransactionsPaid(transactionUUIDs []string, isPaid bool) (int, error) {
	if len(transactionUUIDs) == 0 {
		return 0, fmt.Errorf("select at least one transaction")
	}
	return r.runBulkTransactionUpdate(transactionUUIDs, `
		UPDATE transactions
		SET is_paid = ?,
		    reconciled = CASE WHEN ? = 0 THEN 0 ELSE reconciled END,
		    notified_at = ''
		WHERE uuid = ? AND active = 1;
	`, func(id string) []any { return []any{isPaid, isPaid, id} })
}

// BulkSetTransactionsReconciled updates reconciliation state for multiple active transactions atomically.
func (r *Repository) BulkSetTransactionsReconciled(transactionUUIDs []string, reconciled bool) (int, error) {
	if len(transactionUUIDs) == 0 {
		return 0, fmt.Errorf("select at least one transaction")
	}
	return r.runBulkTransactionUpdate(transactionUUIDs, `
		UPDATE transactions
		SET reconciled = ?,
		    is_paid = CASE WHEN ? = 1 THEN 1 ELSE is_paid END,
		    notified_at = CASE WHEN ? = 1 THEN '' ELSE notified_at END
		WHERE uuid = ? AND active = 1;
	`, func(id string) []any { return []any{reconciled, reconciled, reconciled, id} })
}

// BulkSoftDeleteTransactions archives multiple active transactions atomically.
func (r *Repository) BulkSoftDeleteTransactions(transactionUUIDs []string) (int, error) {
	if len(transactionUUIDs) == 0 {
		return 0, fmt.Errorf("select at least one transaction")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("error starting bulk archive: %w", err)
	}
	defer tx.Rollback()

	seen := make(map[string]bool, len(transactionUUIDs))
	affectedMonths := make(map[string]bool)
	now := time.Now()
	updated := 0
	for _, id := range transactionUUIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		var amountCents int64
		var txDate, desc, reserveSource string
		err := tx.QueryRow(
			"SELECT amount_cents, date, description, COALESCE(reserve_source, '') FROM transactions WHERE uuid = ? AND active = 1;",
			id,
		).Scan(&amountCents, &txDate, &desc, &reserveSource)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("error inspecting transaction %s: %w", id, err)
		}
		if _, err := tx.Exec("UPDATE transactions SET active = 0 WHERE uuid = ? AND active = 1;", id); err != nil {
			return 0, fmt.Errorf("error archiving transaction %s: %w", id, err)
		}
		if reserveSource != "" {
			if err := adjustReserveForWithdrawalMutationTx(
				tx, reserveSource, amountCents, txDate, id,
				fmt.Sprintf("Archived withdrawal: %s", desc), now,
			); err != nil {
				return 0, err
			}
		}
		affectedMonths[monthFromDate(txDate)] = true
		updated++
	}
	for month := range affectedMonths {
		if _, err := reconcileClosedMonthTx(tx, month, "Bulk archive", now); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing bulk archive: %w", err)
	}
	return updated, nil
}

// BulkRestoreTransactions restores multiple archived transactions atomically.
func (r *Repository) BulkRestoreTransactions(transactionUUIDs []string) (int, error) {
	if len(transactionUUIDs) == 0 {
		return 0, fmt.Errorf("select at least one transaction")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("error starting bulk restore: %w", err)
	}
	defer tx.Rollback()

	seen := make(map[string]bool, len(transactionUUIDs))
	affectedMonths := make(map[string]bool)
	now := time.Now()
	updated := 0
	for _, id := range transactionUUIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		var amountCents int64
		var txDate, desc, reserveSource string
		err := tx.QueryRow(
			"SELECT amount_cents, date, description, COALESCE(reserve_source, '') FROM transactions WHERE uuid = ? AND active = 0;",
			id,
		).Scan(&amountCents, &txDate, &desc, &reserveSource)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("error inspecting archived transaction %s: %w", id, err)
		}
		if reserveSource != "" {
			if err := adjustReserveForWithdrawalMutationTx(
				tx, reserveSource, -amountCents, txDate, id,
				fmt.Sprintf("Restored withdrawal: %s", desc), now,
			); err != nil {
				return 0, err
			}
		}
		if _, err := tx.Exec("UPDATE transactions SET active = 1, notified_at = '' WHERE uuid = ? AND active = 0;", id); err != nil {
			return 0, fmt.Errorf("error restoring transaction %s: %w", id, err)
		}
		affectedMonths[monthFromDate(txDate)] = true
		updated++
	}
	for month := range affectedMonths {
		if _, err := reconcileClosedMonthTx(tx, month, "Bulk restore", now); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing bulk restore: %w", err)
	}
	return updated, nil
}

func (r *Repository) runBulkTransactionUpdate(transactionUUIDs []string, query string, argsFor func(string) []any) (int, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("error starting bulk transaction update: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(query)
	if err != nil {
		return 0, fmt.Errorf("error preparing bulk transaction update: %w", err)
	}
	defer stmt.Close()

	seen := make(map[string]bool, len(transactionUUIDs))
	affectedMonths := make(map[string]bool)
	updated := 0
	for _, id := range transactionUUIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		var txDate string
		_ = tx.QueryRow("SELECT date FROM transactions WHERE uuid = ?;", id).Scan(&txDate)
		res, err := stmt.Exec(argsFor(id)...)
		if err != nil {
			return 0, fmt.Errorf("error updating transaction %s: %w", id, err)
		}
		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("error verifying bulk update: %w", err)
		}
		if rowsAffected > 0 && txDate != "" {
			affectedMonths[monthFromDate(txDate)] = true
		}
		updated += int(rowsAffected)
	}
	now := time.Now()
	for month := range affectedMonths {
		if _, err := reconcileClosedMonthTx(tx, month, "Bulk transaction update", now); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing bulk transaction update: %w", err)
	}
	return updated, nil
}

func buildTransactionFilterClause(filters models.TransactionFilters) (string, []interface{}) {
	var whereBuilder strings.Builder
	whereBuilder.WriteString(" WHERE 1 = 1")
	var args []interface{}

	if filters.OnlyArchived {
		whereBuilder.WriteString(" AND active = 0")
	} else if !filters.IncludeArchived {
		whereBuilder.WriteString(" AND active = 1")
	}

	if filters.Search != nil && strings.TrimSpace(*filters.Search) != "" {
		pattern := "%" + strings.ToLower(strings.TrimSpace(*filters.Search)) + "%"
		whereBuilder.WriteString(` AND (
			LOWER(description) LIKE ?
			OR LOWER(category) LIKE ?
			OR LOWER(COALESCE(subcategory, '')) LIKE ?
			OR LOWER(COALESCE(payment_method, '')) LIKE ?
			OR LOWER(COALESCE(installments, '')) LIKE ?
			OR LOWER(COALESCE(tags, '')) LIKE ?
		)`)
		args = append(args, pattern, pattern, pattern, pattern, pattern, pattern)
	}

	// Filter by Description (using LIKE)
	if filters.Description != nil && *filters.Description != "" {
		whereBuilder.WriteString(" AND description LIKE ?")
		args = append(args, "%"+*filters.Description+"%")
	}

	// Filter by Amount (exact or range)
	if filters.AmountCents != nil {
		whereBuilder.WriteString(" AND amount_cents = ?")
		args = append(args, *filters.AmountCents)
	}
	if filters.MinAmountCents != nil {
		whereBuilder.WriteString(" AND amount_cents >= ?")
		args = append(args, *filters.MinAmountCents)
	}
	if filters.MaxAmountCents != nil {
		whereBuilder.WriteString(" AND amount_cents <= ?")
		args = append(args, *filters.MaxAmountCents)
	}

	// Filter by Date (exact or range)
	if filters.Date != nil && *filters.Date != "" {
		whereBuilder.WriteString(" AND date = ?")
		args = append(args, *filters.Date)
	}
	if filters.StartDate != nil && *filters.StartDate != "" {
		whereBuilder.WriteString(" AND date >= ?")
		args = append(args, *filters.StartDate)
	}
	if filters.EndDate != nil && *filters.EndDate != "" {
		whereBuilder.WriteString(" AND date <= ?")
		args = append(args, *filters.EndDate)
	}

	// Filter by Category, Subcategory, PaymentMethod, Tag
	if filters.Category != nil && *filters.Category != "" {
		whereBuilder.WriteString(" AND category = ?")
		args = append(args, *filters.Category)
	}
	if filters.Subcategory != nil && strings.TrimSpace(*filters.Subcategory) != "" {
		whereBuilder.WriteString(" AND TRIM(COALESCE(subcategory, '')) = ?")
		args = append(args, strings.TrimSpace(*filters.Subcategory))
	}
	if filters.PaymentMethod != nil && strings.TrimSpace(*filters.PaymentMethod) != "" {
		whereBuilder.WriteString(" AND TRIM(COALESCE(payment_method, '')) = ?")
		args = append(args, strings.TrimSpace(*filters.PaymentMethod))
	}
	if filters.Tag != nil && strings.TrimSpace(*filters.Tag) != "" {
		tagPattern := "%," + strings.ToLower(strings.TrimSpace(*filters.Tag)) + ",%"
		whereBuilder.WriteString(" AND ',' || REPLACE(REPLACE(LOWER(TRIM(COALESCE(tags, ''))), ', ', ','), ' ,', ',') || ',' LIKE ?")
		args = append(args, tagPattern)
	}
	if filters.IsPaid != nil {
		whereBuilder.WriteString(" AND is_paid = ?")
		args = append(args, *filters.IsPaid)
	}
	if filters.Reconciled != nil {
		whereBuilder.WriteString(" AND reconciled = ?")
		args = append(args, *filters.Reconciled)
	}

	return whereBuilder.String(), args
}

// Fetches transactions based on optional filters
func (r *Repository) GetTransactions(filters models.TransactionFilters) ([]models.Transaction, error) {
	whereClause, args := buildTransactionFilterClause(filters)
	query := "SELECT " + transactionColumns + " FROM transactions" + whereClause + " ORDER BY date DESC, description ASC;"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("error executing dynamic search: %w", err)
	}
	defer rows.Close()

	return r.scanTransactions(rows)
}

// GetTransactionsPage returns a paginated slice of filtered transactions and the total matching count.
func (r *Repository) GetTransactionsPage(filters models.TransactionFilters) (models.TransactionPage, error) {
	page := filters.Page
	if page < 1 {
		page = 1
	}
	pageSize := filters.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 500 {
		pageSize = 500
	}

	result := models.TransactionPage{
		Items:    []models.Transaction{},
		Page:     page,
		PageSize: pageSize,
	}

	whereClause, args := buildTransactionFilterClause(filters)
	countQuery := "SELECT COUNT(*) FROM transactions" + whereClause + ";"
	if err := r.db.QueryRow(countQuery, args...).Scan(&result.TotalCount); err != nil {
		return result, fmt.Errorf("error counting filtered transactions: %w", err)
	}
	if result.TotalCount == 0 {
		result.Page = 1
		return result, nil
	}

	totalPages := (result.TotalCount + pageSize - 1) / pageSize
	if page > totalPages {
		page = totalPages
	}
	result.Page = page

	offset := (page - 1) * pageSize
	query := "SELECT " + transactionColumns + " FROM transactions" + whereClause + " ORDER BY date DESC, description ASC, uuid ASC LIMIT ? OFFSET ?;"
	pageArgs := append(append([]interface{}{}, args...), pageSize, offset)
	rows, err := r.db.Query(query, pageArgs...)
	if err != nil {
		return result, fmt.Errorf("error executing paginated search: %w", err)
	}
	defer rows.Close()

	items, err := r.scanTransactions(rows)
	if err != nil {
		return result, err
	}
	if items != nil {
		result.Items = items
	}
	return result, nil
}

const statementMatchDateWindowDays = 3

func statementMatchDateRange(isoDate string, windowDays int) (string, string, error) {
	parsed, err := time.Parse("2006-01-02", isoDate)
	if err != nil {
		return "", "", fmt.Errorf("invalid statement date %q: %w", isoDate, err)
	}
	if windowDays <= 0 {
		return isoDate, isoDate, nil
	}
	return parsed.AddDate(0, 0, -windowDays).Format("2006-01-02"),
		parsed.AddDate(0, 0, windowDays).Format("2006-01-02"),
		nil
}

// PrepareStatementPreview identifies previously imported rows and reconciliation candidates.
func (r *Repository) PrepareStatementPreview(entries []models.StatementEntry) (models.StatementPreview, error) {
	preview := models.StatementPreview{Rows: make([]models.StatementEntry, 0, len(entries)), Errors: []models.StatementRowError{}}
	selectedMatches := make(map[string]bool)
	for _, entry := range entries {
		var duplicateCount int
		if err := r.db.QueryRow(
			"SELECT COUNT(*) FROM transactions WHERE import_fingerprint = ?;",
			entry.Fingerprint,
		).Scan(&duplicateCount); err != nil {
			return preview, fmt.Errorf("error checking imported statement row: %w", err)
		}
		if duplicateCount > 0 {
			entry.Duplicate = true
			entry.Action = "skip"
			preview.Rows = append(preview.Rows, entry)
			continue
		}

		candidates, err := r.findStatementMatches(entry, false, statementMatchDateWindowDays, -1)
		if err != nil {
			return preview, err
		}
		entry.Candidates = candidates
		entry.Action = "skip"
		switch len(candidates) {
		case 1:
			entry.MatchedTransactionID = candidates[0].TransactionID
			entry.MatchedDescription = candidates[0].Description
			if !selectedMatches[entry.MatchedTransactionID] {
				entry.Action = "reconcile"
				selectedMatches[entry.MatchedTransactionID] = true
			}
		case 0:
			entry.Action = "import"
			reconciledMatches, err := r.findStatementMatches(entry, true, 0, 2)
			if err != nil {
				return preview, err
			}
			if len(reconciledMatches) == 1 {
				entry.MatchedTransactionID = reconciledMatches[0].TransactionID
				entry.MatchedDescription = reconciledMatches[0].Description
				entry.MatchedReconciled = true
				entry.Action = "skip"
			}
		}
		preview.Rows = append(preview.Rows, entry)
	}
	return preview, nil
}

func (r *Repository) findStatementMatches(entry models.StatementEntry, reconciled bool, windowDays int, limit int) ([]models.StatementMatchCandidate, error) {
	minDate, maxDate, err := statementMatchDateRange(entry.Date, windowDays)
	if err != nil {
		return nil, fmt.Errorf("error finding matches for statement row %d: %w", entry.RowNumber, err)
	}
	rows, err := r.db.Query(`
		SELECT t.uuid, t.description, t.date, t.category, COALESCE(t.subcategory, ''), COALESCE(t.payment_method, '')
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1
		  AND t.reconciled = ?
		  AND t.date BETWEEN ? AND ?
		  AND t.amount_cents = ?
		  AND c.type = ?
		ORDER BY ABS(julianday(t.date) - julianday(?)) ASC, t.description ASC, t.uuid ASC
		LIMIT ?;
	`, reconciled, minDate, maxDate, entry.AmountCents, entry.Type, entry.Date, limit)
	if err != nil {
		return nil, fmt.Errorf("error finding matches for statement row %d: %w", entry.RowNumber, err)
	}
	defer rows.Close()

	var matches []models.StatementMatchCandidate
	for rows.Next() {
		var match models.StatementMatchCandidate
		if err := rows.Scan(&match.TransactionID, &match.Description, &match.Date, &match.Category, &match.Subcategory, &match.PaymentMethod); err != nil {
			return nil, fmt.Errorf("error reading a match for statement row %d: %w", entry.RowNumber, err)
		}
		matches = append(matches, match)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading matches for statement row %d: %w", entry.RowNumber, err)
	}
	return matches, nil
}

// ImportStatementRows atomically reconciles matches and imports new transactions.
func (r *Repository) ImportStatementRows(entries []models.StatementEntry, options models.StatementImportOptions) (models.StatementImportResult, error) {
	result := models.StatementImportResult{}
	if len(entries) == 0 {
		return result, fmt.Errorf("select at least one statement row")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return result, fmt.Errorf("error starting statement import: %w", err)
	}
	defer tx.Rollback()

	reconciledRows := make(map[uuid.UUID]int)
	validatedCategoryTypes := make(map[string]int)
	for _, entry := range entries {
		if entry.Type != 1 && entry.Type != -1 {
			return result, fmt.Errorf("statement row %d has an invalid transaction type", entry.RowNumber)
		}
		if err := validateAmountCents(entry.AmountCents); err != nil {
			return result, fmt.Errorf("statement row %d: %w", entry.RowNumber, err)
		}
		if _, err := time.Parse("2006-01-02", entry.Date); err != nil {
			return result, fmt.Errorf("statement row %d has an invalid date", entry.RowNumber)
		}
		if strings.TrimSpace(entry.Description) == "" {
			return result, fmt.Errorf("statement row %d has an empty description", entry.RowNumber)
		}
		expectedFingerprint := statement.Fingerprint(entry.Date, entry.Description, entry.Type, entry.AmountCents, entry.Occurrence)
		if entry.Fingerprint != expectedFingerprint {
			return result, fmt.Errorf("statement row %d has an invalid fingerprint", entry.RowNumber)
		}

		var duplicateCount int
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM transactions WHERE import_fingerprint = ?;",
			entry.Fingerprint,
		).Scan(&duplicateCount); err != nil {
			return result, fmt.Errorf("error checking statement duplicate: %w", err)
		}
		if duplicateCount > 0 || entry.Action == "skip" {
			result.SkippedCount++
			continue
		}

		switch entry.Action {
		case "reconcile":
			matchedID, err := uuid.Parse(entry.MatchedTransactionID)
			if err != nil {
				return result, fmt.Errorf("statement row %d has an invalid matched transaction", entry.RowNumber)
			}
			if rowNumber, exists := reconciledRows[matchedID]; exists {
				return result, fmt.Errorf("statement rows %d and %d cannot reconcile the same transaction", rowNumber, entry.RowNumber)
			}
			minDate, maxDate, err := statementMatchDateRange(entry.Date, statementMatchDateWindowDays)
			if err != nil {
				return result, fmt.Errorf("statement row %d: %w", entry.RowNumber, err)
			}
			updateResult, err := tx.Exec(`
				UPDATE transactions
				SET reconciled = 1, is_paid = 1, import_fingerprint = ?, notified_at = ''
				WHERE uuid = ?
				  AND active = 1
				  AND reconciled = 0
				  AND date BETWEEN ? AND ?
				  AND amount_cents = ?
				  AND category IN (SELECT name FROM categories WHERE type = ?);
			`, entry.Fingerprint, entry.MatchedTransactionID, minDate, maxDate, entry.AmountCents, entry.Type)
			if err != nil {
				return result, fmt.Errorf("error reconciling statement row %d: %w", entry.RowNumber, err)
			}
			rowsAffected, err := updateResult.RowsAffected()
			if err != nil || rowsAffected != 1 {
				return result, fmt.Errorf("the match for statement row %d is no longer available", entry.RowNumber)
			}
			reconciledRows[matchedID] = entry.RowNumber
			result.ReconciledCount++
		case "import":
			category := entry.Category
			if category == "" {
				category = options.ExpenseCategory
				if entry.Type == 1 {
					category = options.IncomeCategory
				}
			}
			if validatedCategoryTypes[category] != entry.Type {
				if err := validateImportCategory(tx, category, entry.Type); err != nil {
					return result, fmt.Errorf("statement row %d: %w", entry.RowNumber, err)
				}
				validatedCategoryTypes[category] = entry.Type
			}
			subcategory := resolveStatementText(entry.Subcategory, options.Subcategory)
			paymentMethod := resolveStatementText(entry.PaymentMethod, options.PaymentMethod)
			tags := resolveStatementText(entry.Tags, options.Tags)
			if _, err := tx.Exec(`
				INSERT INTO transactions (
					uuid, description, amount_cents, date, category, subcategory,
					payment_method, installments, tags, is_paid, reconciled,
					import_fingerprint, active
				) VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, 1, 1, ?, 1);
			`, uuid.New(), entry.Description, entry.AmountCents, entry.Date, category,
				subcategory, paymentMethod, tags, entry.Fingerprint); err != nil {
				return result, fmt.Errorf("error importing statement row %d: %w", entry.RowNumber, err)
			}
			result.ImportedCount++
		default:
			return result, fmt.Errorf("statement row %d has an unsupported action: %s", entry.RowNumber, entry.Action)
		}
	}

	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("error committing statement import: %w", err)
	}
	return result, nil
}

func resolveStatementText(override *string, fallback string) string {
	if override != nil {
		return strings.TrimSpace(*override)
	}
	return strings.TrimSpace(fallback)
}

func validateImportCategory(tx *sql.Tx, category string, expectedType int) error {
	var count int
	if err := tx.QueryRow(
		"SELECT COUNT(*) FROM categories WHERE name = ? AND type = ? AND active = 1;",
		category,
		expectedType,
	).Scan(&count); err != nil {
		return fmt.Errorf("error validating import category: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("choose an active category for imported %s", map[int]string{1: "income", -1: "expenses"}[expectedType])
	}
	return nil
}

// Fetches an active Transaction by its UUID
func (r *Repository) GetTransactionByID(uuid string) (models.Transaction, error) {
	query := "SELECT " + transactionColumns + " FROM transactions WHERE uuid = ? AND active = 1;"
	t, err := scanTransaction(r.db.QueryRow(query, uuid))
	if err != nil {
		if err == sql.ErrNoRows {
			return t, fmt.Errorf("no active transaction found with the UUID: %s", uuid)
		}
		return t, fmt.Errorf("error searching by UUID: %w", err)
	}

	return t, nil
}

// --- HELPER FUNCTIONS ---

func scanTransaction(row interface{ Scan(...any) error }, extraFields ...any) (models.Transaction, error) {
	var t models.Transaction
	fields := []any{&t.UUID, &t.Description, &t.AmountCents, &t.Date, &t.Category, &t.Subcategory,
		&t.PaymentMethod, &t.Installments, &t.Tags, &t.IsPaid, &t.Reconciled, &t.ReserveSource, &t.Active}
	err := row.Scan(append(fields, extraFields...)...)
	return t, err
}

// scanTransactions (Helper)
func (r *Repository) scanTransactions(rows *sql.Rows) ([]models.Transaction, error) {
	var transactions []models.Transaction

	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, fmt.Errorf("error scanning row: %w", err)
		}
		transactions = append(transactions, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error in result rows: %w", err)
	}

	return transactions, nil
}

// --- NOTIFICATIONS ---

// GetPendingNotifications returns unpaid transactions due today (or overdue) that haven't been notified today.
func (r *Repository) GetPendingNotifications(todayDate string) ([]models.Transaction, error) {
	query := `
		SELECT t.uuid, t.description, t.amount_cents, t.date, t.category, t.subcategory,
		       t.payment_method, t.installments, t.tags, t.is_paid, t.reconciled, t.reserve_source, t.active
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1
		  AND t.is_paid = 0
		  AND t.date <= ?
		  AND COALESCE(t.notified_at, '') != ?
		  AND c.active = 1
		  AND c.type = -1
	`

	rows, err := r.db.Query(query, todayDate, todayDate)
	if err != nil {
		return nil, fmt.Errorf("error fetching pending notifications: %w", err)
	}
	defer rows.Close()

	return r.scanTransactions(rows)
}

// MarkAsNotified updates the notified_at field so we don't notify again on the same day.
func (r *Repository) MarkAsNotified(uuid string, date string) error {
	query := "UPDATE transactions SET notified_at = ? WHERE uuid = ?"
	result, err := r.db.Exec(query, date, uuid)
	if err != nil {
		return fmt.Errorf("error marking transaction as notified: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("error checking notified transaction: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("no transaction found with UUID: %s", uuid)
	}

	return nil
}

// GetNotificationsEnabled returns the persisted payment reminder preference.
func (r *Repository) GetNotificationsEnabled() (bool, error) {
	var value string
	if err := r.db.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?;",
		notificationsEnabledSettingKey,
	).Scan(&value); err != nil {
		return false, fmt.Errorf("error reading notification settings: %w", err)
	}

	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("invalid notification setting %q: %w", value, err)
	}

	return enabled, nil
}

// SetNotificationsEnabled persists whether payment reminders are enabled.
func (r *Repository) SetNotificationsEnabled(enabled bool) error {
	_, err := r.db.Exec(
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value;`,
		notificationsEnabledSettingKey,
		strconv.FormatBool(enabled),
	)
	if err != nil {
		return fmt.Errorf("error updating notification settings: %w", err)
	}

	return nil
}

// GetCurrencyCode returns the ISO currency code used to format monetary values.
func (r *Repository) GetCurrencyCode() (string, error) {
	var currencyCode string
	if err := r.db.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?;",
		currencyCodeSettingKey,
	).Scan(&currencyCode); err != nil {
		return "", fmt.Errorf("error reading currency settings: %w", err)
	}
	if !supportedCurrencyCodes[currencyCode] {
		return "", fmt.Errorf("unsupported stored currency code: %s", currencyCode)
	}
	return currencyCode, nil
}

// SetCurrencyCode persists the ISO currency code used by the interface.
func (r *Repository) SetCurrencyCode(currencyCode string) error {
	currencyCode = strings.ToUpper(strings.TrimSpace(currencyCode))
	if !supportedCurrencyCodes[currencyCode] {
		return fmt.Errorf("unsupported currency code: %s", currencyCode)
	}

	_, err := r.db.Exec(
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value;`,
		currencyCodeSettingKey,
		currencyCode,
	)
	if err != nil {
		return fmt.Errorf("error updating currency settings: %w", err)
	}
	return nil
}

// GetLocale returns the persisted interface locale, defaulting to en-US when unset.
func (r *Repository) GetLocale() (string, error) {
	var locale string
	err := r.db.QueryRow(
		"SELECT value FROM app_settings WHERE key = ?;",
		localeSettingKey,
	).Scan(&locale)
	if err == sql.ErrNoRows {
		return "en-US", nil
	}
	if err != nil {
		return "", fmt.Errorf("error reading locale settings: %w", err)
	}
	if !supportedLocales[locale] {
		return "", fmt.Errorf("unsupported stored locale: %s", locale)
	}
	return locale, nil
}

// SetLocale persists the interface locale used for language, dates, and currency formatting.
func (r *Repository) SetLocale(locale string) error {
	locale = strings.TrimSpace(locale)
	if !supportedLocales[locale] {
		return fmt.Errorf("unsupported locale: %s", locale)
	}
	_, err := r.db.Exec(
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value;`,
		localeSettingKey,
		locale,
	)
	if err != nil {
		return fmt.Errorf("error updating locale settings: %w", err)
	}
	return nil
}

// --- SETTINGS CRUD ---

func validateSettingsTable(tableName string) error {
	allowedTables := map[string]bool{"subcategories": true, "payment_methods": true, "tags": true}
	if !allowedTables[tableName] {
		return fmt.Errorf("invalid table name: %s", tableName)
	}
	return nil
}

func (r *Repository) GetSettings(tableName string) ([]models.SettingItem, error) {
	return r.listSettings(tableName, false)
}

// ListSettings returns active and archived items so archived entries can be restored.
func (r *Repository) ListSettings(tableName string) ([]models.SettingItem, error) {
	return r.listSettings(tableName, true)
}

func (r *Repository) listSettings(tableName string, includeArchived bool) ([]models.SettingItem, error) {
	if err := validateSettingsTable(tableName); err != nil {
		return nil, err
	}

	query := fmt.Sprintf("SELECT uuid, name, active FROM %s WHERE active = 1 OR ? ORDER BY active DESC, name ASC;", tableName)
	rows, err := r.db.Query(query, includeArchived)
	if err != nil {
		return nil, fmt.Errorf("error fetching %s: %w", tableName, err)
	}
	defer rows.Close()

	items := []models.SettingItem{}
	for rows.Next() {
		var item models.SettingItem
		var activeInt int
		if err := rows.Scan(&item.UUID, &item.Name, &activeInt); err != nil {
			return nil, fmt.Errorf("error scanning row in %s: %w", tableName, err)
		}
		item.Active = activeInt == 1
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error in result rows for %s: %w", tableName, err)
	}

	return items, nil
}

func checkSettingNameConflict(queryer interface{ QueryRow(string, ...any) *sql.Row }, tableName string, name string, excludeUUID string) error {
	var existingActive int
	query := fmt.Sprintf("SELECT active FROM %s WHERE name = ? AND uuid != ?;", tableName)
	err := queryer.QueryRow(query, name, excludeUUID).Scan(&existingActive)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("error checking existing %s: %w", tableName, err)
	}
	if existingActive == 0 {
		return fmt.Errorf("%q is archived; restore it instead of creating a duplicate", name)
	}
	return fmt.Errorf("%q already exists", name)
}

func (r *Repository) SaveSetting(tableName string, item models.SettingItem) error {
	if err := validateSettingsTable(tableName); err != nil {
		return err
	}
	name := strings.TrimSpace(item.Name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if err := checkSettingNameConflict(r.db, tableName, name, ""); err != nil {
		return err
	}

	activeInt := 0
	if item.Active {
		activeInt = 1
	}

	query := fmt.Sprintf("INSERT INTO %s (uuid, name, active) VALUES (?, ?, ?);", tableName)
	_, err := r.db.Exec(query, item.UUID, name, activeInt)
	if err != nil {
		return fmt.Errorf("error inserting into %s: %w", tableName, err)
	}
	return nil
}

// settingReferenceColumns maps each settings table to the column that stores its
// names in the transactions and recurring_schedules tables.
var settingReferenceColumns = map[string]string{
	"subcategories":   "subcategory",
	"payment_methods": "payment_method",
	"tags":            "tags",
}

// UpdateSetting renames an active setting and, in the same database transaction,
// propagates the new name to every transaction (active or archived) and recurring
// schedule that references the old name.
func (r *Repository) UpdateSetting(tableName string, item models.SettingItem) error {
	if err := validateSettingsTable(tableName); err != nil {
		return err
	}
	name := strings.TrimSpace(item.Name)
	if name == "" {
		return fmt.Errorf("name is required")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting %s update: %w", tableName, err)
	}
	defer tx.Rollback()

	var oldName string
	err = tx.QueryRow(fmt.Sprintf("SELECT name FROM %s WHERE uuid = ? AND active = 1;", tableName), item.UUID).Scan(&oldName)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no active item found in %s with UUID: %s", tableName, item.UUID)
	}
	if err != nil {
		return fmt.Errorf("error finding %s item: %w", tableName, err)
	}
	if err := checkSettingNameConflict(tx, tableName, name, item.UUID); err != nil {
		return err
	}
	if oldName == name {
		return nil
	}

	if _, err := tx.Exec(fmt.Sprintf("UPDATE %s SET name = ? WHERE uuid = ?;", tableName), name, item.UUID); err != nil {
		return fmt.Errorf("error updating %s: %w", tableName, err)
	}

	column := settingReferenceColumns[tableName]
	for _, referenceTable := range []string{"transactions", "recurring_schedules"} {
		if column == "tags" {
			if err := renameTagReferences(tx, referenceTable, oldName, name); err != nil {
				return err
			}
			continue
		}
		query := fmt.Sprintf("UPDATE %s SET %s = ? WHERE TRIM(%s) = ?;", referenceTable, column, column)
		if _, err := tx.Exec(query, name, oldName); err != nil {
			return fmt.Errorf("error renaming %s references in %s: %w", column, referenceTable, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing %s update: %w", tableName, err)
	}
	return nil
}

// renameTagReferences replaces an exact tag inside the comma-separated tag lists of a table.
func renameTagReferences(tx *sql.Tx, table string, oldName string, newName string) error {
	// instr is a case-sensitive substring prefilter; replaceTag performs the exact token match.
	rows, err := tx.Query(fmt.Sprintf("SELECT uuid, tags FROM %s WHERE instr(tags, ?) > 0;", table), oldName)
	if err != nil {
		return fmt.Errorf("error finding tag references in %s: %w", table, err)
	}
	type tagUpdate struct {
		id   string
		tags string
	}
	var updates []tagUpdate
	for rows.Next() {
		var id, tags string
		if err := rows.Scan(&id, &tags); err != nil {
			rows.Close()
			return fmt.Errorf("error reading tag references in %s: %w", table, err)
		}
		if renamed, changed := replaceTag(tags, oldName, newName); changed {
			updates = append(updates, tagUpdate{id: id, tags: renamed})
		}
	}
	if err := closeRows(rows, table+" tag references"); err != nil {
		return err
	}

	// Updates run after the rows are closed so the query and writes do not overlap on the connection.
	for _, update := range updates {
		if _, err := tx.Exec(fmt.Sprintf("UPDATE %s SET tags = ? WHERE uuid = ?;", table), update.tags, update.id); err != nil {
			return fmt.Errorf("error renaming tag references in %s: %w", table, err)
		}
	}
	return nil
}

// replaceTag swaps an exact tag in a comma-separated list and removes duplicates created by the rename.
func replaceTag(tags string, oldName string, newName string) (string, bool) {
	parts := strings.Split(tags, ",")
	result := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	changed := false
	for _, part := range parts {
		tag := strings.TrimSpace(part)
		if tag == "" {
			continue
		}
		if tag == oldName {
			tag = newName
			changed = true
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		result = append(result, tag)
	}
	if !changed {
		return tags, false
	}
	return strings.Join(result, ", "), true
}

func (r *Repository) SoftDeleteSetting(tableName string, uuid string) error {
	if err := validateSettingsTable(tableName); err != nil {
		return err
	}

	query := fmt.Sprintf("UPDATE %s SET active = 0 WHERE uuid = ? AND active = 1;", tableName)
	res, err := r.db.Exec(query, uuid)
	if err != nil {
		return fmt.Errorf("error executing soft delete on %s: %w", tableName, err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil || rowsAffected == 0 {
		return fmt.Errorf("no active item found in %s with UUID: %s", tableName, uuid)
	}
	return nil
}

// RestoreSetting makes an archived setting item active again.
func (r *Repository) RestoreSetting(tableName string, uuid string) error {
	if err := validateSettingsTable(tableName); err != nil {
		return err
	}

	query := fmt.Sprintf("UPDATE %s SET active = 1 WHERE uuid = ? AND active = 0;", tableName)
	res, err := r.db.Exec(query, uuid)
	if err != nil {
		return fmt.Errorf("error restoring item in %s: %w", tableName, err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil || rowsAffected == 0 {
		return fmt.Errorf("no archived item found in %s with UUID: %s", tableName, uuid)
	}
	return nil
}

// --- CATEGORIES CRUD ---

func checkCategoryNameConflict(queryer interface{ QueryRow(string, ...any) *sql.Row }, name string, excludeUUID string) error {
	var existingActive int
	err := queryer.QueryRow("SELECT active FROM categories WHERE name = ? AND uuid != ?;", name, excludeUUID).Scan(&existingActive)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("error checking existing categories: %w", err)
	}
	if existingActive == 0 {
		return fmt.Errorf("column %q is archived; restore it in Settings instead", name)
	}
	return fmt.Errorf("a column named %q already exists", name)
}

// AddCategory adds a new dynamic column category
func (r *Repository) AddCategory(name string, t int) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("column name is required")
	}
	if t != 1 && t != -1 {
		return fmt.Errorf("column type must be income (1) or expense (-1)")
	}
	if err := checkCategoryNameConflict(r.db, name, ""); err != nil {
		return err
	}
	var nextSortOrder int
	if err := r.db.QueryRow("SELECT COALESCE(MAX(sort_order), -1) + 1 FROM categories;").Scan(&nextSortOrder); err != nil {
		return fmt.Errorf("error determining column order: %w", err)
	}
	id := uuid.New().String()
	query := "INSERT INTO categories (uuid, name, type, active, sort_order) VALUES (?, ?, ?, 1, ?)"
	_, err := r.db.Exec(query, id, name, t, nextSortOrder)
	return err
}

// GetCategories returns all active categories
func (r *Repository) GetCategories() ([]models.Category, error) {
	return r.listCategories(false)
}

// ListCategories returns active and archived categories so archived columns can be restored.
func (r *Repository) ListCategories() ([]models.Category, error) {
	return r.listCategories(true)
}

func (r *Repository) listCategories(includeArchived bool) ([]models.Category, error) {
	query := "SELECT uuid, name, type, active, sort_order FROM categories WHERE active = 1 OR ? ORDER BY active DESC, sort_order ASC, ROWID ASC"
	rows, err := r.db.Query(query, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := []models.Category{}
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.UUID, &c.Name, &c.Type, &c.Active, &c.SortOrder); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categories, nil
}

// ReorderCategories persists a custom display order for all active columns atomically.
func (r *Repository) ReorderCategories(orderedUUIDs []string) error {
	if len(orderedUUIDs) == 0 {
		return fmt.Errorf("column order must not be empty")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting category reorder: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.Query("SELECT uuid FROM categories WHERE active = 1;")
	if err != nil {
		return fmt.Errorf("error reading active categories: %w", err)
	}
	activeSet := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("error scanning active category: %w", err)
		}
		activeSet[id] = true
	}
	if err := closeRows(rows, "active categories"); err != nil {
		return err
	}

	if len(orderedUUIDs) != len(activeSet) {
		return fmt.Errorf("column order must include every active column exactly once")
	}
	seen := make(map[string]bool, len(orderedUUIDs))
	for _, id := range orderedUUIDs {
		if !activeSet[id] || seen[id] {
			return fmt.Errorf("column order contains an unknown, inactive, or duplicate column")
		}
		seen[id] = true
	}

	for index, id := range orderedUUIDs {
		if _, err := tx.Exec("UPDATE categories SET sort_order = ? WHERE uuid = ? AND active = 1;", index, id); err != nil {
			return fmt.Errorf("error updating column order: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing column order: %w", err)
	}
	return nil
}

// UpdateCategory updates category
func (r *Repository) UpdateCategory(uuid string, name string, t int) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("column name is required")
	}
	if t != 1 && t != -1 {
		return fmt.Errorf("column type must be income (1) or expense (-1)")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting category update: %w", err)
	}
	defer tx.Rollback()
	var oldName string
	var oldType int
	if err := tx.QueryRow("SELECT name, type FROM categories WHERE uuid = ? AND active = 1;", uuid).Scan(&oldName, &oldType); err != nil {
		return fmt.Errorf("error finding active category: %w", err)
	}
	if err := checkCategoryNameConflict(tx, name, uuid); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE categories SET name = ?, type = ? WHERE uuid = ?;", name, t, uuid); err != nil {
		return fmt.Errorf("error updating category: %w", err)
	}
	if _, err := tx.Exec(`
		UPDATE transactions
		SET category = ?, reconciled = CASE WHEN ? THEN 0 ELSE reconciled END
		WHERE category = ?;
	`, name, t != oldType, oldName); err != nil {
		return fmt.Errorf("error updating transaction categories: %w", err)
	}
	for _, query := range []string{
		"UPDATE recurring_schedules SET category = ? WHERE category = ?;",
		"UPDATE budgets SET category = ? WHERE category = ?;",
	} {
		if _, err := tx.Exec(query, name, oldName); err != nil {
			return fmt.Errorf("error updating category references: %w", err)
		}
	}
	if t != -1 {
		if _, err := tx.Exec("DELETE FROM budgets WHERE category = ?;", name); err != nil {
			return fmt.Errorf("error removing incompatible category budgets: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing category update: %w", err)
	}
	return nil
}

// SoftDeleteCategory
func (r *Repository) SoftDeleteCategory(uuid string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting category archive: %w", err)
	}
	defer tx.Rollback()
	var categoryName string
	if err := tx.QueryRow("SELECT name FROM categories WHERE uuid = ? AND active = 1;", uuid).Scan(&categoryName); err != nil {
		return fmt.Errorf("error finding active category: %w", err)
	}
	if _, err := tx.Exec("UPDATE categories SET active = 0 WHERE uuid = ?;", uuid); err != nil {
		return fmt.Errorf("error archiving category: %w", err)
	}
	if _, err := tx.Exec("UPDATE recurring_schedules SET active = 0 WHERE category = ?;", categoryName); err != nil {
		return fmt.Errorf("error stopping category recurring schedules: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing category archive: %w", err)
	}
	return nil
}

// RestoreCategory makes an archived column category active again.
// Recurring rules previously stopped when the column was archived remain stopped until reactivated.
func (r *Repository) RestoreCategory(uuid string) error {
	res, err := r.db.Exec("UPDATE categories SET active = 1 WHERE uuid = ? AND active = 0;", uuid)
	if err != nil {
		return fmt.Errorf("error restoring category: %w", err)
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil || rowsAffected == 0 {
		return fmt.Errorf("no archived category found with UUID: %s", uuid)
	}
	return nil
}
