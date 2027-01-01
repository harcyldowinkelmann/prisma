package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"prisma/internal/database"
	"prisma/internal/models"
	"prisma/internal/notifier"
	"prisma/internal/statement"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const maxBackupFileSize int64 = 100 * 1024 * 1024

// App struct
type App struct {
	ctx                     context.Context
	db                      *database.Repository
	startupDone             chan struct{}
	startupErr              error
	startupDialog           sync.Once
	backgroundCancel        context.CancelFunc
	notifierDone            <-chan struct{}
	recurringGenerationDone <-chan struct{}
	recurringGenerationMu   sync.Mutex
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{startupDone: make(chan struct{})}
}

// startup initializes the database before the frontend starts using it.
func (a *App) startup(ctx context.Context, openRepository func() (*database.Repository, error)) {
	defer close(a.startupDone)
	a.ctx = ctx

	repo, err := openRepository()
	if err != nil {
		a.startupErr = err
		fmt.Fprintf(os.Stderr, "Prisma could not initialize SQLite: %v\n", err)
		return
	}

	// Injects the repository into the App struct
	a.db = repo
	throughDate := lastDayOfCurrentMonth()
	lastGeneratedThrough := ""
	if _, err := a.GenerateRecurringTransactions(throughDate); err != nil {
		fmt.Printf("ERROR GENERATING RECURRING TRANSACTIONS: %v\n", err)
	} else {
		lastGeneratedThrough = throughDate
	}
	if _, err := a.db.ReconcileClosedMonths(time.Now()); err != nil {
		fmt.Printf("ERROR RECONCILING CLOSED MONTHS FOR RESERVES: %v\n", err)
	}

	backgroundCtx, cancel := context.WithCancel(ctx)
	a.backgroundCancel = cancel
	a.notifierDone = notifier.StartBackgroundNotifier(backgroundCtx, repo)
	a.recurringGenerationDone = a.startRecurringGeneration(backgroundCtx, lastGeneratedThrough)
}

// WaitForStartup reports whether the frontend can safely use the database.
func (a *App) WaitForStartup() bool {
	<-a.startupDone
	return a.startupErr == nil
}

func (a *App) reportStartupFailure(ctx context.Context, showDialog func(context.Context, runtime.MessageDialogOptions) (string, error), quit func(context.Context)) {
	if a.WaitForStartup() {
		return
	}
	a.startupDialog.Do(func() {
		_, err := showDialog(ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   "Prisma could not start",
			Message: fmt.Sprintf("Prisma could not initialize its local SQLite database. The application will close.\n\nDetails: %v", a.startupErr),
			Buttons: []string{"OK"},
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Could not show the startup error dialog: %v\n", err)
		}
		quit(ctx)
	})
}

// shutdown stops background services before the application exits.
func (a *App) shutdown(_ context.Context) {
	select {
	case <-a.startupDone:
	default:
		return
	}
	if a.backgroundCancel == nil {
		return
	}
	a.backgroundCancel()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for _, done := range []<-chan struct{}{a.notifierDone, a.recurringGenerationDone} {
		if done == nil {
			continue
		}
		select {
		case <-done:
		case <-timer.C:
			fmt.Println("Timed out while stopping the background services.")
			return
		}
	}
}

// SaveTransaction is the bridge function the Vue frontend will call.
func (a *App) SaveTransaction(description string, amount string, date string, category string, subcategory string, paymentMethod string, installments string, tags string, isPaid bool) (string, error) {
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return "", err
	}
	newUUID := uuid.New()

	// 2. Create the data model
	newTransaction := models.Transaction{
		UUID:          newUUID,
		Description:   description,
		AmountCents:   amountCents,
		Date:          date,
		Category:      category,
		Subcategory:   subcategory,
		PaymentMethod: paymentMethod,
		Installments:  installments,
		Tags:          tags,
		IsPaid:        isPaid,
		Active:        true,
	}

	// 3. Call the "backend" layer (Repository)
	err = a.db.SaveTransaction(newTransaction)
	if err != nil {
		// Return error to Vue.js
		return "", fmt.Errorf("error saving to database: %w", err)
	}

	// Return a success string and 'nil' for error
	return "Transaction saved successfully!", nil
}

// SaveInstallmentTransactions creates one transaction or an exact monthly installment plan.
func (a *App) SaveInstallmentTransactions(description string, amount string, date string, category string, subcategory string, paymentMethod string, tags string, isPaid bool, installmentCount int) (string, error) {
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return "", err
	}
	transaction := models.Transaction{
		Description: strings.TrimSpace(description), AmountCents: amountCents, Date: date,
		Category: category, Subcategory: subcategory, PaymentMethod: paymentMethod,
		Tags: tags, IsPaid: isPaid, Active: true,
	}
	if err := a.db.SaveInstallmentTransactions(transaction, installmentCount); err != nil {
		return "", err
	}
	return "Transaction plan saved successfully!", nil
}

func (a *App) GetInstallmentPlans() ([]models.InstallmentPlan, error) {
	return a.db.GetInstallmentPlans()
}

func (a *App) UpdateFutureInstallment(transactionUUID, description, amount, date, category, subcategory, paymentMethod, tags string) error {
	id, err := uuid.Parse(transactionUUID)
	if err != nil {
		return fmt.Errorf("invalid installment UUID: %w", err)
	}
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return err
	}
	return a.db.UpdateFutureInstallment(models.Transaction{
		UUID: id, Description: description, AmountCents: amountCents, Date: date,
		Category: category, Subcategory: subcategory, PaymentMethod: paymentMethod, Tags: tags,
	}, time.Now())
}

func (a *App) UpdateFutureInstallments(planID, description, category, subcategory, paymentMethod, tags string) (int, error) {
	if _, err := uuid.Parse(planID); err != nil {
		return 0, fmt.Errorf("invalid installment plan UUID: %w", err)
	}
	return a.db.UpdateFutureInstallments(planID, description, category, subcategory, paymentMethod, tags, time.Now())
}

func (a *App) ArchiveRemainingInstallments(planID string) (int, error) {
	if _, err := uuid.Parse(planID); err != nil {
		return 0, fmt.Errorf("invalid installment plan UUID: %w", err)
	}
	return a.db.ArchiveRemainingInstallments(planID)
}

// UpdateTransaction updates an existing active transaction.
func (a *App) UpdateTransaction(transactionUUID string, description string, amount string, date string, category string, subcategory string, paymentMethod string, installments string, tags string, isPaid bool) (string, error) {
	parsedUUID, err := uuid.Parse(transactionUUID)
	if err != nil {
		return "", fmt.Errorf("invalid transaction UUID: %w", err)
	}
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return "", err
	}

	transaction := models.Transaction{
		UUID:          parsedUUID,
		Description:   description,
		AmountCents:   amountCents,
		Date:          date,
		Category:      category,
		Subcategory:   subcategory,
		PaymentMethod: paymentMethod,
		Installments:  installments,
		Tags:          tags,
		IsPaid:        isPaid,
		Active:        true,
	}

	if err := a.db.UpdateTransaction(transaction); err != nil {
		return "", fmt.Errorf("error updating transaction: %w", err)
	}
	return "Transaction updated successfully!", nil
}

// parseAmountToCents converts a user-entered decimal string without using
// floating-point arithmetic, preventing rounding errors at the data boundary.
func parseAmountToCents(amount string) (int64, error) {
	amount = strings.TrimSpace(amount)
	parts := strings.Split(amount, ".")
	if len(parts) > 2 || amount == "" {
		return 0, fmt.Errorf("amount must be a positive number with at most two decimal places")
	}

	wholePart := parts[0]
	if wholePart == "" {
		wholePart = "0"
	}
	fractionPart := ""
	if len(parts) == 2 {
		fractionPart = parts[1]
	}
	if len(fractionPart) > 2 || !containsOnlyDigits(wholePart) || !containsOnlyDigits(fractionPart) {
		return 0, fmt.Errorf("amount must be a positive number with at most two decimal places")
	}

	fractionPart += strings.Repeat("0", 2-len(fractionPart))
	wholePart = strings.TrimLeft(wholePart, "0")
	if wholePart == "" {
		wholePart = "0"
	}

	cents, err := strconv.ParseInt(wholePart+fractionPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount is too large: %w", err)
	}
	if cents <= 0 {
		return 0, fmt.Errorf("amount must be greater than zero")
	}
	if cents > models.MaxSafeAmountCents {
		return 0, fmt.Errorf("amount exceeds the maximum supported value")
	}
	return cents, nil
}

func containsOnlyDigits(value string) bool {
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func lastDayOfCurrentMonth() string {
	return lastDayOfMonth(time.Now())
}

func (a *App) SoftDeleteTransaction(uuid string) (string, error) {
	if uuid == "" {
		return "", fmt.Errorf("provided UUID is empty")
	}

	err := a.db.SoftDeleteTransaction(uuid)
	if err != nil {
		return "", err
	}

	return "Transaction archived successfully!", nil
}

// RestoreTransaction restores an archived transaction.
func (a *App) RestoreTransaction(uuid string) (string, error) {
	if uuid == "" {
		return "", fmt.Errorf("provided UUID is empty")
	}
	if err := a.db.RestoreTransaction(uuid); err != nil {
		return "", err
	}
	return "Transaction restored successfully!", nil
}

// SetTransactionPaid changes whether an active transaction is paid or pending.
func (a *App) SetTransactionPaid(transactionUUID string, isPaid bool) error {
	if _, err := uuid.Parse(transactionUUID); err != nil {
		return fmt.Errorf("invalid transaction UUID: %w", err)
	}
	return a.db.SetTransactionPaid(transactionUUID, isPaid)
}

// SetTransactionReconciled changes whether a transaction matches a bank statement.
func (a *App) SetTransactionReconciled(transactionUUID string, reconciled bool) error {
	if _, err := uuid.Parse(transactionUUID); err != nil {
		return fmt.Errorf("invalid transaction UUID: %w", err)
	}
	return a.db.SetTransactionReconciled(transactionUUID, reconciled)
}

func validateTransactionUUIDs(uuids []string) error {
	if len(uuids) == 0 {
		return fmt.Errorf("select at least one transaction")
	}
	for _, id := range uuids {
		if _, err := uuid.Parse(id); err != nil {
			return fmt.Errorf("invalid transaction UUID: %w", err)
		}
	}
	return nil
}

// BulkSetTransactionsPaid updates payment status for multiple active transactions.
func (a *App) BulkSetTransactionsPaid(uuids []string, isPaid bool) (int, error) {
	if err := validateTransactionUUIDs(uuids); err != nil {
		return 0, err
	}
	return a.db.BulkSetTransactionsPaid(uuids, isPaid)
}

// BulkSetTransactionsReconciled updates reconciliation status for multiple active transactions.
func (a *App) BulkSetTransactionsReconciled(uuids []string, reconciled bool) (int, error) {
	if err := validateTransactionUUIDs(uuids); err != nil {
		return 0, err
	}
	return a.db.BulkSetTransactionsReconciled(uuids, reconciled)
}

// BulkSoftDeleteTransactions archives multiple active transactions.
func (a *App) BulkSoftDeleteTransactions(uuids []string) (int, error) {
	if err := validateTransactionUUIDs(uuids); err != nil {
		return 0, err
	}
	return a.db.BulkSoftDeleteTransactions(uuids)
}

// BulkRestoreTransactions restores multiple archived transactions.
func (a *App) BulkRestoreTransactions(uuids []string) (int, error) {
	if err := validateTransactionUUIDs(uuids); err != nil {
		return 0, err
	}
	return a.db.BulkRestoreTransactions(uuids)
}

// --- SETTINGS CRUD BRIDGE ---

func (a *App) GetSettings(tableName string) ([]models.SettingItem, error) {
	return a.db.GetSettings(tableName)
}

func (a *App) ListSettings(tableName string) ([]models.SettingItem, error) {
	return a.db.ListSettings(tableName)
}

func (a *App) AddSetting(tableName string, name string) error {
	newUUID := uuid.New().String()
	item := models.SettingItem{
		UUID:   newUUID,
		Name:   name,
		Active: true,
	}
	return a.db.SaveSetting(tableName, item)
}

func (a *App) UpdateSetting(tableName string, uuid string, newName string) error {
	item := models.SettingItem{
		UUID: uuid,
		Name: newName,
	}
	return a.db.UpdateSetting(tableName, item)
}

func (a *App) InactivateSetting(tableName string, uuid string) error {
	return a.db.SoftDeleteSetting(tableName, uuid)
}

func (a *App) RestoreSetting(tableName string, itemUUID string) error {
	if _, err := uuid.Parse(itemUUID); err != nil {
		return fmt.Errorf("invalid setting UUID: %w", err)
	}
	return a.db.RestoreSetting(tableName, itemUUID)
}

// GetNotificationsEnabled returns whether payment reminders are enabled.
func (a *App) GetNotificationsEnabled() (bool, error) {
	return a.db.GetNotificationsEnabled()
}

// GetNotificationsSupported reports whether desktop notifications are supported on this OS.
func (a *App) GetNotificationsSupported() bool {
	return notifier.IsSupported()
}

// SetNotificationsEnabled persists the payment reminder preference.
func (a *App) SetNotificationsEnabled(enabled bool) error {
	return a.db.SetNotificationsEnabled(enabled)
}

// GetCurrencyCode returns the currency selected for monetary values.
func (a *App) GetCurrencyCode() (string, error) {
	return a.db.GetCurrencyCode()
}

// SetCurrencyCode persists the currency selected for monetary values.
func (a *App) SetCurrencyCode(currencyCode string) error {
	return a.db.SetCurrencyCode(currencyCode)
}

// GetLocale returns the locale selected for language, dates, and monetary formatting.
func (a *App) GetLocale() (string, error) {
	return a.db.GetLocale()
}

// SetLocale persists the locale selected for language, dates, and monetary formatting.
func (a *App) SetLocale(locale string) error {
	return a.db.SetLocale(locale)
}

// ExportTransactionsCSV saves every active and archived transaction to a spreadsheet-friendly file.
func (a *App) ExportTransactionsCSV() (string, error) {
	content, err := a.db.BuildTransactionsCSV()
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Transactions",
		DefaultFilename: "prisma-transactions-" + time.Now().Format("2006-01-02") + ".csv",
		Filters: []runtime.FileFilter{
			{DisplayName: "CSV Files (*.csv)", Pattern: "*.csv"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	path = ensureFileExtension(path, ".csv")
	if err := os.WriteFile(path, content, 0600); err != nil {
		return "", fmt.Errorf("error saving transaction export: %w", err)
	}
	return path, nil
}

// CreateBackup saves a complete, versioned snapshot of Prisma data.
func (a *App) CreateBackup() (string, error) {
	backup, err := a.db.BuildBackup(time.Now())
	if err != nil {
		return "", err
	}
	content, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		return "", fmt.Errorf("error encoding backup: %w", err)
	}
	content = append(content, '\n')

	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Create Prisma Backup",
		DefaultFilename: "prisma-backup-" + time.Now().Format("2006-01-02-150405") + ".json",
		Filters: []runtime.FileFilter{
			{DisplayName: "Prisma Backup Files (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	path = ensureFileExtension(path, ".json")
	if err := os.WriteFile(path, content, 0600); err != nil {
		return "", fmt.Errorf("error saving backup: %w", err)
	}
	return path, nil
}

// RestoreBackup opens, validates, and atomically restores a complete Prisma backup.
func (a *App) RestoreBackup() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Restore Prisma Backup",
		Filters: []runtime.FileFilter{
			{DisplayName: "Prisma Backup Files (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}

	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("error inspecting backup file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("the selected backup is not a regular file")
	}
	if info.Size() > maxBackupFileSize {
		return "", fmt.Errorf("the selected backup exceeds the 100 MB limit")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("error reading backup file: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var backup models.BackupData
	if err := decoder.Decode(&backup); err != nil {
		return "", fmt.Errorf("invalid backup file: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return "", fmt.Errorf("invalid backup file: unexpected trailing content")
	}
	if err := a.db.RestoreBackup(backup); err != nil {
		return "", err
	}
	return path, nil
}

func ensureFileExtension(path string, extension string) string {
	if strings.EqualFold(filepath.Ext(path), extension) {
		return path
	}
	return path + extension
}

// GetFinancialMetrics returns calculated totals for an inclusive date range.
func (a *App) GetFinancialMetrics(startDate string, endDate string) (models.FinancialMetrics, error) {
	return a.db.GetFinancialMetrics(startDate, endDate)
}

// GetSpendingReport returns expense breakdowns for an inclusive date range.
func (a *App) GetSpendingReport(startDate string, endDate string) (models.SpendingReport, error) {
	return a.db.GetSpendingReport(startDate, endDate)
}

// GetIncomeReport returns income breakdowns for an inclusive date range.
func (a *App) GetIncomeReport(startDate string, endDate string) (models.SpendingReport, error) {
	return a.db.GetIncomeReport(startDate, endDate)
}

// GetCashFlowReport returns monthly income, expense, and balance totals for an inclusive date range.
func (a *App) GetCashFlowReport(startDate string, endDate string) (models.CashFlowReport, error) {
	return a.db.GetCashFlowReport(startDate, endDate)
}

// Fetches an active Transaction by its UUID
func (a *App) GetTransactionByID(uuid string) (models.Transaction, error) {
	return a.db.GetTransactionByID(uuid)
}

// GetTransactions is the bridge for dynamic search.
// Ex: { "description": "market", "category": "Variable Expenses" }
func (a *App) GetTransactions(filters models.TransactionFilters) ([]models.Transaction, error) {
	return a.db.GetTransactions(filters)
}

// GetTransactionsPage returns one paginated slice of transactions matching the given filters.
func (a *App) GetTransactionsPage(filters models.TransactionFilters) (models.TransactionPage, error) {
	return a.db.GetTransactionsPage(filters)
}

// InspectStatementCSV returns columns and detected mappings without changing data.
func (a *App) InspectStatementCSV(content string, delimiter string, hasHeader bool) (models.StatementInspection, error) {
	return statement.Inspect(content, delimiter, hasHeader)
}

// PreviewStatementCSV parses rows and identifies duplicates or reconciliation matches.
func (a *App) PreviewStatementCSV(content string, options models.StatementParseOptions) (models.StatementPreview, error) {
	parsed, err := statement.Parse(content, options)
	if err != nil {
		return parsed, err
	}
	prepared, err := a.db.PrepareStatementPreview(parsed.Rows)
	if err != nil {
		return parsed, err
	}
	prepared.Errors = parsed.Errors
	return prepared, nil
}

// ImportStatementRows applies the user-confirmed preview atomically.
func (a *App) ImportStatementRows(entries []models.StatementEntry, options models.StatementImportOptions) (models.StatementImportResult, error) {
	return a.db.ImportStatementRows(entries, options)
}

// AddRecurringSchedule stores a rule and generates its occurrences through the current month.
func (a *App) AddRecurringSchedule(description string, amount string, startDate string, endDate string, frequency string, category string, subcategory string, paymentMethod string, tags string, isPaid bool) error {
	schedule, err := recurringScheduleFromInput(description, amount, startDate, endDate, frequency, category, subcategory, paymentMethod, tags, isPaid)
	if err != nil {
		return err
	}
	schedule.UUID = uuid.New().String()
	a.recurringGenerationMu.Lock()
	defer a.recurringGenerationMu.Unlock()
	if err := a.db.SaveRecurringSchedule(schedule); err != nil {
		return err
	}
	if _, err = a.db.GenerateRecurringTransactions(lastDayOfCurrentMonth()); err != nil {
		_ = a.db.SoftDeleteRecurringSchedule(schedule.UUID)
		return err
	}
	return nil
}

func recurringScheduleFromInput(description, amount, startDate, endDate, frequency, category, subcategory, paymentMethod, tags string, isPaid bool) (models.RecurringSchedule, error) {
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return models.RecurringSchedule{}, err
	}
	return models.RecurringSchedule{
		Description: description, AmountCents: amountCents, StartDate: startDate, EndDate: endDate,
		Frequency: frequency, Category: category, Subcategory: subcategory,
		PaymentMethod: paymentMethod, Tags: tags, IsPaid: isPaid,
	}, nil
}

func (a *App) GetRecurringSchedules() ([]models.RecurringSchedule, error) {
	return a.db.ListRecurringSchedules()
}

func (a *App) UpdateRecurringSchedule(scheduleUUID, description, amount, startDate, endDate, frequency, category, subcategory, paymentMethod, tags string, isPaid bool) error {
	if _, err := uuid.Parse(scheduleUUID); err != nil {
		return fmt.Errorf("invalid recurring schedule UUID: %w", err)
	}
	schedule, err := recurringScheduleFromInput(description, amount, startDate, endDate, frequency, category, subcategory, paymentMethod, tags, isPaid)
	if err != nil {
		return err
	}
	schedule.UUID = scheduleUUID
	a.recurringGenerationMu.Lock()
	defer a.recurringGenerationMu.Unlock()
	return a.db.UpdateRecurringSchedule(schedule, time.Now())
}

func (a *App) ReactivateRecurringSchedule(scheduleUUID string) error {
	if _, err := uuid.Parse(scheduleUUID); err != nil {
		return fmt.Errorf("invalid recurring schedule UUID: %w", err)
	}
	a.recurringGenerationMu.Lock()
	defer a.recurringGenerationMu.Unlock()
	return a.db.ReactivateRecurringSchedule(scheduleUUID, time.Now())
}

func (a *App) StopRecurringSchedule(scheduleUUID string) error {
	if _, err := uuid.Parse(scheduleUUID); err != nil {
		return fmt.Errorf("invalid recurring schedule UUID: %w", err)
	}
	a.recurringGenerationMu.Lock()
	defer a.recurringGenerationMu.Unlock()
	return a.db.SoftDeleteRecurringSchedule(scheduleUUID)
}

func (a *App) GenerateRecurringTransactions(throughDate string) (int, error) {
	a.recurringGenerationMu.Lock()
	defer a.recurringGenerationMu.Unlock()
	return a.db.GenerateRecurringTransactions(throughDate)
}

func (a *App) SaveBudget(month string, category string, amount string) error {
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return err
	}
	return a.db.SaveBudget(month, category, amountCents)
}

func (a *App) DeleteBudget(month string, category string) error {
	return a.db.DeleteBudget(month, category)
}

func (a *App) CopyBudgetsFromPreviousMonth(month string) (int, error) {
	return a.db.CopyBudgetsFromPreviousMonth(month)
}

func (a *App) GetBudgetSummaries(month string) ([]models.BudgetSummary, error) {
	return a.db.GetBudgetSummaries(month)
}

// --- CATEGORIES BRIDGE ---

func (a *App) AddCategory(name string, t int) error {
	return a.db.AddCategory(name, t)
}

func (a *App) GetCategories() ([]models.Category, error) {
	return a.db.GetCategories()
}

func (a *App) ListCategories() ([]models.Category, error) {
	return a.db.ListCategories()
}

func (a *App) UpdateCategory(uuid string, name string, t int) error {
	return a.db.UpdateCategory(uuid, name, t)
}

func (a *App) SoftDeleteCategory(uuid string) error {
	return a.db.SoftDeleteCategory(uuid)
}

func (a *App) RestoreCategory(categoryUUID string) error {
	if _, err := uuid.Parse(categoryUUID); err != nil {
		return fmt.Errorf("invalid category UUID: %w", err)
	}
	return a.db.RestoreCategory(categoryUUID)
}

func (a *App) ReorderCategories(orderedUUIDs []string) error {
	if len(orderedUUIDs) == 0 {
		return fmt.Errorf("column order must not be empty")
	}
	for _, id := range orderedUUIDs {
		if _, err := uuid.Parse(id); err != nil {
			return fmt.Errorf("invalid category UUID: %w", err)
		}
	}
	return a.db.ReorderCategories(orderedUUIDs)
}

// --- RESERVES / EMERGENCY FUND BRIDGE ---

func parseNonNegativeAmountToCents(amount string) (int64, error) {
	amount = strings.TrimSpace(amount)
	if amount == "" || amount == "0" || amount == "0.0" || amount == "0.00" {
		return 0, nil
	}
	return parseAmountToCents(amount)
}

func (a *App) GetReserveOverview() (models.ReserveOverview, error) {
	return a.db.GetReserveOverview()
}

func (a *App) CreateReserve(name string, initialBalance string, target string) (models.Reserve, error) {
	initialCents, err := parseNonNegativeAmountToCents(initialBalance)
	if err != nil {
		return models.Reserve{}, fmt.Errorf("initial balance: %w", err)
	}
	targetCents, err := parseNonNegativeAmountToCents(target)
	if err != nil {
		return models.Reserve{}, fmt.Errorf("target amount: %w", err)
	}
	return a.db.CreateReserve(name, initialCents, targetCents, time.Now())
}

func (a *App) UpdateReserve(reserveUUID string, name string, target string) error {
	if _, err := uuid.Parse(reserveUUID); err != nil {
		return fmt.Errorf("invalid reserve UUID: %w", err)
	}
	targetCents, err := parseNonNegativeAmountToCents(target)
	if err != nil {
		return fmt.Errorf("target amount: %w", err)
	}
	return a.db.UpdateReserve(reserveUUID, name, targetCents)
}

func (a *App) ArchiveReserve(reserveUUID string) error {
	if _, err := uuid.Parse(reserveUUID); err != nil {
		return fmt.Errorf("invalid reserve UUID: %w", err)
	}
	return a.db.ArchiveReserve(reserveUUID)
}

func (a *App) AdjustReserveBalance(reserveUUID string, newBalance string, note string) (models.ReserveMovement, error) {
	if _, err := uuid.Parse(reserveUUID); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("invalid reserve UUID: %w", err)
	}
	balanceCents, err := parseNonNegativeAmountToCents(newBalance)
	if err != nil {
		return models.ReserveMovement{}, fmt.Errorf("balance: %w", err)
	}
	return a.db.AdjustReserveBalance(reserveUUID, balanceCents, note, time.Now())
}

func (a *App) TransferIncomeToReserve(transactionUUID string, reserveUUID string, amount string, note string) (models.ReserveMovement, error) {
	if _, err := uuid.Parse(transactionUUID); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("invalid transaction UUID: %w", err)
	}
	if strings.TrimSpace(reserveUUID) != "" {
		if _, err := uuid.Parse(reserveUUID); err != nil {
			return models.ReserveMovement{}, fmt.Errorf("invalid reserve UUID: %w", err)
		}
	}
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return models.ReserveMovement{}, err
	}
	return a.db.TransferIncomeToReserve(transactionUUID, reserveUUID, amountCents, note, time.Now())
}

func (a *App) WithdrawFromReserve(reserveUUID string, amount string, date string, categoryName string, description string, note string) (models.Transaction, error) {
	if strings.TrimSpace(reserveUUID) != "" {
		if _, err := uuid.Parse(reserveUUID); err != nil {
			return models.Transaction{}, fmt.Errorf("invalid reserve UUID: %w", err)
		}
	}
	amountCents, err := parseAmountToCents(amount)
	if err != nil {
		return models.Transaction{}, err
	}
	return a.db.WithdrawFromReserve(reserveUUID, amountCents, date, categoryName, description, note, time.Now())
}

func (a *App) SetReserveAutoSweep(enabled bool, fromMonth string) error {
	return a.db.SetReserveAutoSweep(enabled, fromMonth)
}

func (a *App) ReconcileClosedMonthsNow() ([]models.ReserveMonthReconciliation, error) {
	return a.db.ReconcileClosedMonths(time.Now())
}
