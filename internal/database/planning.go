package database

import (
	"database/sql"
	"fmt"
	"prisma/internal/models"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SaveInstallmentTransactions splits a total into exact monthly installments atomically.
func (r *Repository) SaveInstallmentTransactions(transaction models.Transaction, installmentCount int) error {
	if installmentCount < 1 || installmentCount > 120 {
		return fmt.Errorf("installment count must be between 1 and 120")
	}
	if err := validateAmountCents(transaction.AmountCents); err != nil {
		return err
	}
	startDate, err := time.Parse("2006-01-02", transaction.Date)
	if err != nil {
		return fmt.Errorf("invalid installment start date: %w", err)
	}
	if err := validateActiveCategory(r.db, transaction.Category, 0); err != nil {
		return err
	}

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting installment plan: %w", err)
	}
	defer tx.Rollback()

	baseAmount := transaction.AmountCents / int64(installmentCount)
	remainder := transaction.AmountCents % int64(installmentCount)
	if baseAmount == 0 {
		return fmt.Errorf("the total amount must contain at least one cent per installment")
	}
	groupID := ""
	if installmentCount > 1 {
		groupID = uuid.New().String()
	}

	affectedMonths := make(map[string]bool)
	for index := 0; index < installmentCount; index++ {
		amountCents := baseAmount
		if int64(index) < remainder {
			amountCents++
		}
		installments := ""
		if installmentCount > 1 {
			installments = fmt.Sprintf("%d/%d", index+1, installmentCount)
		}
		installmentDate := addMonthsClamped(startDate, index).Format("2006-01-02")
		if _, err := tx.Exec(`
			INSERT INTO transactions (
				uuid, description, amount_cents, date, category, subcategory,
				payment_method, installments, tags, is_paid, reconciled,
				installment_group, active
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, 1);
		`, uuid.New(), transaction.Description, amountCents, installmentDate,
			transaction.Category, transaction.Subcategory, transaction.PaymentMethod,
			installments, transaction.Tags, transaction.IsPaid, groupID); err != nil {
			return fmt.Errorf("error saving installment %d of %d: %w", index+1, installmentCount, err)
		}
		affectedMonths[monthFromDate(installmentDate)] = true
	}
	now := time.Now()
	for month := range affectedMonths {
		if _, err := reconcileClosedMonthTx(tx, month, transaction.Description, now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing installment plan: %w", err)
	}
	return nil
}

// SaveRecurringSchedule validates and stores a recurring transaction rule.
func (r *Repository) SaveRecurringSchedule(schedule models.RecurringSchedule) error {
	trimRecurringScheduleText(&schedule)
	if err := validateRecurringSchedule(schedule); err != nil {
		return err
	}
	if err := validateActiveCategory(r.db, schedule.Category, 0); err != nil {
		return err
	}
	_, err := r.db.Exec(`
		INSERT INTO recurring_schedules (`+recurringScheduleColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?);
	`, schedule.UUID, schedule.Description, schedule.AmountCents,
		schedule.StartDate, schedule.EndDate, schedule.Frequency, schedule.Category,
		schedule.Subcategory, schedule.PaymentMethod, schedule.Tags, schedule.IsPaid, schedule.GenerateFrom)
	if err != nil {
		return fmt.Errorf("error saving recurring schedule: %w", err)
	}
	return nil
}

func trimRecurringScheduleText(schedule *models.RecurringSchedule) {
	schedule.Description = strings.TrimSpace(schedule.Description)
	schedule.Subcategory = strings.TrimSpace(schedule.Subcategory)
	schedule.PaymentMethod = strings.TrimSpace(schedule.PaymentMethod)
	schedule.Tags = strings.TrimSpace(schedule.Tags)
}

func validateRecurringSchedule(schedule models.RecurringSchedule) error {
	if strings.TrimSpace(schedule.Description) == "" {
		return fmt.Errorf("recurring description is required")
	}
	if err := validateAmountCents(schedule.AmountCents); err != nil {
		return err
	}
	start, err := time.Parse("2006-01-02", schedule.StartDate)
	if err != nil {
		return fmt.Errorf("invalid recurring start date: %w", err)
	}
	if schedule.EndDate != "" {
		end, err := time.Parse("2006-01-02", schedule.EndDate)
		if err != nil {
			return fmt.Errorf("invalid recurring end date: %w", err)
		}
		if end.Before(start) {
			return fmt.Errorf("recurring end date must not be before the start date")
		}
	}
	if schedule.Frequency != "weekly" && schedule.Frequency != "monthly" && schedule.Frequency != "yearly" {
		return fmt.Errorf("unsupported recurring frequency: %s", schedule.Frequency)
	}
	if schedule.GenerateFrom != "" {
		if _, err := time.Parse("2006-01-02", schedule.GenerateFrom); err != nil {
			return fmt.Errorf("invalid recurring generation start date: %w", err)
		}
	}
	return nil
}

const recurringScheduleColumns = `uuid, description, amount_cents, start_date, end_date, frequency,
	category, subcategory, payment_method, tags, is_paid, active, generate_from`

func scanRecurringSchedule(row interface{ Scan(...any) error }) (models.RecurringSchedule, error) {
	var schedule models.RecurringSchedule
	err := row.Scan(
		&schedule.UUID, &schedule.Description, &schedule.AmountCents,
		&schedule.StartDate, &schedule.EndDate, &schedule.Frequency,
		&schedule.Category, &schedule.Subcategory, &schedule.PaymentMethod,
		&schedule.Tags, &schedule.IsPaid, &schedule.Active, &schedule.GenerateFrom,
	)
	return schedule, err
}

// GetRecurringSchedules returns active rules ordered by their first occurrence.
func (r *Repository) GetRecurringSchedules() ([]models.RecurringSchedule, error) {
	return listRecurringSchedules(r.db, false)
}

// ListRecurringSchedules includes stopped rules so they can be edited or reactivated.
func (r *Repository) ListRecurringSchedules() ([]models.RecurringSchedule, error) {
	return listRecurringSchedules(r.db, true)
}

func listRecurringSchedules(queryer rowsQueryer, includeStopped bool) ([]models.RecurringSchedule, error) {
	rows, err := queryer.Query(`
		SELECT `+recurringScheduleColumns+` FROM recurring_schedules
		WHERE active = 1 OR ?
		ORDER BY active DESC, start_date, description, uuid;
	`, includeStopped)
	if err != nil {
		return nil, fmt.Errorf("error fetching recurring schedules: %w", err)
	}
	defer rows.Close()

	schedules := []models.RecurringSchedule{}
	for rows.Next() {
		schedule, err := scanRecurringSchedule(rows)
		if err != nil {
			return nil, fmt.Errorf("error scanning recurring schedule: %w", err)
		}
		schedules = append(schedules, schedule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating recurring schedules: %w", err)
	}
	return schedules, nil
}

// UpdateRecurringSchedule edits a rule while preserving its UUID, status and generated transactions.
func (r *Repository) UpdateRecurringSchedule(schedule models.RecurringSchedule, now time.Time) error {
	return r.changeRecurringSchedule(schedule.UUID, &schedule, now)
}

// ReactivateRecurringSchedule resumes generation without backfilling the stopped period.
func (r *Repository) ReactivateRecurringSchedule(scheduleUUID string, now time.Time) error {
	return r.changeRecurringSchedule(scheduleUUID, nil, now)
}

// A nil edit resumes the stored rule. The change and new occurrences are committed together.
func (r *Repository) changeRecurringSchedule(scheduleUUID string, edit *models.RecurringSchedule, now time.Time) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting recurring rule change: %w", err)
	}
	defer tx.Rollback()

	stored, err := scanRecurringSchedule(tx.QueryRow(
		"SELECT "+recurringScheduleColumns+" FROM recurring_schedules WHERE uuid = ?;", scheduleUUID,
	))
	if err == sql.ErrNoRows {
		return fmt.Errorf("recurring rule not found")
	}
	if err != nil {
		return fmt.Errorf("error reading recurring rule: %w", err)
	}
	if edit == nil && stored.Active {
		return nil
	}

	schedule := stored
	if edit == nil {
		schedule.Active = true
	} else {
		schedule = *edit
		schedule.Active = stored.Active
		schedule.GenerateFrom = stored.GenerateFrom
		trimRecurringScheduleText(&schedule)
	}
	if err := validateRecurringSchedule(schedule); err != nil {
		return err
	}
	if err := validateActiveCategory(tx, schedule.Category, 0); err != nil {
		return err
	}
	if schedule.Active {
		schedule.GenerateFrom, err = nextGenerationStart(tx, schedule, now)
		if err != nil {
			return err
		}
		if edit == nil && schedule.EndDate != "" && schedule.EndDate < schedule.GenerateFrom {
			return fmt.Errorf("extend the end date before reactivating this rule")
		}
	}
	if _, err := tx.Exec(`
		UPDATE recurring_schedules
		SET description = ?, amount_cents = ?, start_date = ?, end_date = ?, frequency = ?,
		    category = ?, subcategory = ?, payment_method = ?, tags = ?, is_paid = ?, active = ?, generate_from = ?
		WHERE uuid = ?;
	`, schedule.Description, schedule.AmountCents, schedule.StartDate, schedule.EndDate,
		schedule.Frequency, schedule.Category, schedule.Subcategory, schedule.PaymentMethod, schedule.Tags, schedule.IsPaid,
		schedule.Active, schedule.GenerateFrom, schedule.UUID); err != nil {
		return fmt.Errorf("error updating recurring rule: %w", err)
	}
	if schedule.Active {
		lastDay := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		if _, err := generateScheduleOccurrences(tx, schedule, lastDay); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error committing recurring rule change: %w", err)
	}
	return nil
}

func nextGenerationStart(tx *sql.Tx, schedule models.RecurringSchedule, now time.Time) (string, error) {
	start := max(schedule.GenerateFrom, now.Format("2006-01-02"))
	var lastOccurrence string
	if err := tx.QueryRow(
		"SELECT COALESCE(MAX(occurrence_date), '') FROM transactions WHERE recurrence_id = ?;", schedule.UUID,
	).Scan(&lastOccurrence); err != nil {
		return "", fmt.Errorf("error reading latest generated occurrence: %w", err)
	}
	if lastOccurrence >= start {
		date, err := time.Parse("2006-01-02", lastOccurrence)
		if err != nil {
			return "", fmt.Errorf("invalid last recurring occurrence: %w", err)
		}
		start = date.AddDate(0, 0, 1).Format("2006-01-02")
	}
	return start, nil
}

// SoftDeleteRecurringSchedule stops future generation without changing past occurrences.
func (r *Repository) SoftDeleteRecurringSchedule(scheduleUUID string) error {
	result, err := r.db.Exec("UPDATE recurring_schedules SET active = 0 WHERE uuid = ? AND active = 1;", scheduleUUID)
	if err != nil {
		return fmt.Errorf("error stopping recurring schedule: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil || rowsAffected != 1 {
		return fmt.Errorf("no active recurring schedule found with UUID: %s", scheduleUUID)
	}
	return nil
}

// GenerateRecurringTransactions creates missing occurrences through an inclusive date.
func (r *Repository) GenerateRecurringTransactions(throughDate string) (int, error) {
	through, err := time.Parse("2006-01-02", throughDate)
	if err != nil {
		return 0, fmt.Errorf("invalid recurring generation date: %w", err)
	}
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("error starting recurring generation: %w", err)
	}
	defer tx.Rollback()
	schedules, err := listRecurringSchedules(tx, false)
	if err != nil {
		return 0, err
	}
	generatedCount := 0
	for _, schedule := range schedules {
		count, err := generateScheduleOccurrences(tx, schedule, through)
		if err != nil {
			return 0, err
		}
		generatedCount += count
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing recurring generation: %w", err)
	}
	return generatedCount, nil
}

func generateScheduleOccurrences(tx *sql.Tx, schedule models.RecurringSchedule, through time.Time) (int, error) {
	start, err := time.Parse("2006-01-02", schedule.StartDate)
	if err != nil {
		return 0, fmt.Errorf("invalid recurring start date: %w", err)
	}
	if schedule.EndDate != "" {
		end, err := time.Parse("2006-01-02", schedule.EndDate)
		if err != nil {
			return 0, fmt.Errorf("invalid recurring end date: %w", err)
		}
		if end.Before(through) {
			through = end
		}
	}
	var generateFrom time.Time
	if schedule.GenerateFrom != "" {
		generateFrom, err = time.Parse("2006-01-02", schedule.GenerateFrom)
		if err != nil {
			return 0, fmt.Errorf("invalid recurring generation start date: %w", err)
		}
	}
	frequencyTitle := map[string]string{"weekly": "Weekly", "monthly": "Monthly", "yearly": "Yearly"}[schedule.Frequency]
	if frequencyTitle == "" {
		return 0, fmt.Errorf("recurring schedule %s has an unsupported frequency", schedule.UUID)
	}

	generatedCount := 0
	for occurrenceIndex := 0; ; occurrenceIndex++ {
		occurrence := recurringOccurrence(start, schedule.Frequency, occurrenceIndex)
		if occurrence.After(through) {
			break
		}
		if schedule.GenerateFrom != "" && occurrence.Before(generateFrom) {
			continue
		}
		occurrenceDate := occurrence.Format("2006-01-02")
		result, err := tx.Exec(`
			INSERT INTO transactions (
				uuid, description, amount_cents, date, category, subcategory,
				payment_method, installments, tags, is_paid, reconciled,
				recurrence_id, occurrence_date, active
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, 1)
			ON CONFLICT(recurrence_id, occurrence_date) WHERE recurrence_id != '' DO NOTHING;
		`, uuid.New(), schedule.Description, schedule.AmountCents, occurrenceDate,
			schedule.Category, schedule.Subcategory, schedule.PaymentMethod, "Recurring: "+frequencyTitle,
			schedule.Tags, schedule.IsPaid, schedule.UUID, occurrenceDate)
		if err != nil {
			return 0, fmt.Errorf("error generating recurring occurrence: %w", err)
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("error verifying recurring occurrence: %w", err)
		}
		generatedCount += int(rowsAffected)
	}
	return generatedCount, nil
}

// SaveBudget creates or replaces a monthly category limit.
func (r *Repository) SaveBudget(month string, category string, limitCents int64) error {
	if _, err := time.Parse("2006-01", month); err != nil {
		return fmt.Errorf("invalid budget month: %w", err)
	}
	if err := validateAmountCents(limitCents); err != nil {
		return fmt.Errorf("invalid budget limit: %w", err)
	}
	if err := validateActiveCategory(r.db, category, -1); err != nil {
		return err
	}
	_, err := r.db.Exec(`
		INSERT INTO budgets (uuid, month, category, limit_cents)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(month, category) DO UPDATE SET limit_cents = excluded.limit_cents;
	`, uuid.New(), month, category, limitCents)
	if err != nil {
		return fmt.Errorf("error saving budget: %w", err)
	}
	return nil
}

// DeleteBudget removes one monthly category limit.
func (r *Repository) DeleteBudget(month string, category string) error {
	result, err := r.db.Exec("DELETE FROM budgets WHERE month = ? AND category = ?;", month, category)
	if err != nil {
		return fmt.Errorf("error deleting budget: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil || rowsAffected != 1 {
		return fmt.Errorf("no budget found for %s in %s", category, month)
	}
	return nil
}

// CopyBudgetsFromPreviousMonth copies active expense category budgets from the
// immediately preceding calendar month into targetMonth without overwriting
// limits that already exist in targetMonth.
func (r *Repository) CopyBudgetsFromPreviousMonth(targetMonth string) (int, error) {
	targetStart, err := time.Parse("2006-01", targetMonth)
	if err != nil {
		return 0, fmt.Errorf("invalid budget month: %w", err)
	}
	previousMonth := targetStart.AddDate(0, -1, 0).Format("2006-01")

	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("error starting budget copy: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.Query(`
		SELECT b.category, b.limit_cents
		FROM budgets b
		INNER JOIN categories c ON c.name = b.category AND c.active = 1 AND c.type = -1
		WHERE b.month = ?
		ORDER BY b.category;
	`, previousMonth)
	if err != nil {
		return 0, fmt.Errorf("error reading previous month budgets: %w", err)
	}
	type sourceBudget struct {
		category   string
		limitCents int64
	}
	var sources []sourceBudget
	for rows.Next() {
		var item sourceBudget
		if err := rows.Scan(&item.category, &item.limitCents); err != nil {
			rows.Close()
			return 0, fmt.Errorf("error scanning previous month budget: %w", err)
		}
		sources = append(sources, item)
	}
	if err := closeRows(rows, "previous month budgets"); err != nil {
		return 0, err
	}
	if len(sources) == 0 {
		return 0, fmt.Errorf("no budgets found for %s", previousMonth)
	}

	copiedCount := 0
	for _, item := range sources {
		result, err := tx.Exec(`
			INSERT INTO budgets (uuid, month, category, limit_cents)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(month, category) DO NOTHING;
		`, uuid.New(), targetMonth, item.category, item.limitCents)
		if err != nil {
			return 0, fmt.Errorf("error copying budget for %s: %w", item.category, err)
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("error verifying copied budget for %s: %w", item.category, err)
		}
		copiedCount += int(rowsAffected)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("error committing copied budgets: %w", err)
	}
	return copiedCount, nil
}

// GetBudgetSummaries calculates category spending for one calendar month.
func (r *Repository) GetBudgetSummaries(month string) ([]models.BudgetSummary, error) {
	start, err := time.Parse("2006-01", month)
	if err != nil {
		return nil, fmt.Errorf("invalid budget month: %w", err)
	}
	startDate := start.Format("2006-01-02")
	endDate := addMonthsClamped(start, 1).AddDate(0, 0, -1).Format("2006-01-02")
	rows, err := r.db.Query(`
		SELECT b.uuid, b.month, b.category, b.limit_cents,
		       COALESCE(SUM(t.amount_cents), 0)
		FROM budgets b
		INNER JOIN categories c ON c.name = b.category AND c.active = 1 AND c.type = -1
		LEFT JOIN transactions t
		       ON t.category = b.category
		      AND t.active = 1
		      AND t.date BETWEEN ? AND ?
		WHERE b.month = ?
		GROUP BY b.uuid, b.month, b.category, b.limit_cents
		ORDER BY b.category;
	`, startDate, endDate, month)
	if err != nil {
		return nil, fmt.Errorf("error calculating budgets: %w", err)
	}
	defer rows.Close()

	summaries := []models.BudgetSummary{}
	for rows.Next() {
		var summary models.BudgetSummary
		if err := rows.Scan(&summary.UUID, &summary.Month, &summary.Category, &summary.LimitCents, &summary.SpentCents); err != nil {
			return nil, fmt.Errorf("error scanning budget: %w", err)
		}
		if summary.SpentCents > models.MaxSafeAmountCents {
			return nil, fmt.Errorf("budget spending exceeds the maximum exact supported value")
		}
		summary.RemainingCents = summary.LimitCents - summary.SpentCents
		summary.PercentageUsed = float64(summary.SpentCents) / float64(summary.LimitCents) * 100
		summary.OverBudget = summary.SpentCents > summary.LimitCents
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating budgets: %w", err)
	}
	return summaries, nil
}

func validateActiveCategory(queryer interface{ QueryRow(string, ...any) *sql.Row }, category string, expectedType int) error {
	var categoryType int
	if err := queryer.QueryRow(
		"SELECT type FROM categories WHERE name = ? AND active = 1;",
		strings.TrimSpace(category),
	).Scan(&categoryType); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("choose an active category")
		}
		return fmt.Errorf("error validating category: %w", err)
	}
	if expectedType != 0 && categoryType != expectedType {
		return fmt.Errorf("the selected category has the wrong transaction type")
	}
	return nil
}

func recurringOccurrence(start time.Time, frequency string, index int) time.Time {
	switch frequency {
	case "weekly":
		return start.AddDate(0, 0, index*7)
	case "yearly":
		return addMonthsClamped(start, index*12)
	default:
		return addMonthsClamped(start, index)
	}
}

func addMonthsClamped(date time.Time, months int) time.Time {
	firstOfTarget := time.Date(date.Year(), date.Month()+time.Month(months), 1, 0, 0, 0, 0, date.Location())
	lastDay := time.Date(firstOfTarget.Year(), firstOfTarget.Month()+1, 0, 0, 0, 0, 0, date.Location()).Day()
	day := date.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, 0, 0, 0, 0, date.Location())
}
