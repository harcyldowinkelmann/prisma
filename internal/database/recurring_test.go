package database

import (
	"prisma/internal/models"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRecurringGenerationHonorsACustomInclusiveDateBeyondTheOldLimit(t *testing.T) {
	repo := newTestRepository(t)
	start := time.Date(1800, time.January, 1, 0, 0, 0, 0, time.UTC)
	first := start.AddDate(0, 0, 12000*7)
	last := first.AddDate(0, 0, 7)
	through := last.Format("2006-01-02")
	schedule := models.RecurringSchedule{
		UUID: uuid.NewString(), Description: "Weekly subscription", AmountCents: 2000,
		StartDate: start.Format("2006-01-02"), Frequency: "weekly", Category: "Fixed Expenses",
		GenerateFrom: first.Format("2006-01-02"),
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save recurring schedule: %v", err)
	}
	if count, err := repo.GenerateRecurringTransactions(through); err != nil || count != 2 {
		t.Fatalf("generate through chosen date: count=%d, err=%v", count, err)
	}
	if count, err := repo.GenerateRecurringTransactions(through); err != nil || count != 0 {
		t.Fatalf("expected no duplicate occurrences: count=%d, err=%v", count, err)
	}
	rows, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil || len(rows) != 2 || rows[0].Date != through || rows[1].Date != schedule.GenerateFrom {
		t.Fatalf("expected exactly the two occurrences through the selected date: %#v, %v", rows, err)
	}
}

func TestRecurringScheduleEditStartsAfterTheLastGeneratedOccurrence(t *testing.T) {
	repo := newTestRepository(t)
	schedule := models.RecurringSchedule{
		UUID: uuid.NewString(), Description: "Monthly subscription", AmountCents: 1000,
		StartDate: "2027-01-31", Frequency: "monthly", Category: "Fixed Expenses",
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save schedule: %v", err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-02-28"); err != nil || count != 2 {
		t.Fatalf("generate initial occurrences: count=%d, err=%v", count, err)
	}
	before, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil || len(before) != 2 {
		t.Fatalf("read original occurrences: %#v, %v", before, err)
	}
	// The archived February occurrence still counts as previously generated.
	if err := repo.SoftDeleteTransaction(before[0].UUID.String()); err != nil {
		t.Fatalf("archive latest occurrence: %v", err)
	}
	before[0].Active = false
	schedule.Description = " Weekly subscription "
	schedule.Subcategory = " Services "
	schedule.PaymentMethod = " Card "
	schedule.Tags = " Home "
	schedule.AmountCents = 1250
	schedule.StartDate = "2027-02-01"
	schedule.Frequency = "weekly"
	schedule.Category = "Variable Expenses"
	schedule.IsPaid = true
	if err := repo.UpdateRecurringSchedule(schedule, time.Date(2027, time.February, 10, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("edit active schedule: %v", err)
	}
	active, err := repo.GetRecurringSchedules()
	if err != nil || len(active) != 1 || active[0].UUID != schedule.UUID || active[0].GenerateFrom != "2027-03-01" {
		t.Fatalf("expected the same rule with a March generation cutoff: %#v, %v", active, err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-03-15"); err != nil || count != 3 {
		t.Fatalf("generate future weekly occurrences: count=%d, err=%v", count, err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-03-15"); err != nil || count != 0 {
		t.Fatalf("expected repeat generation to create no rows: count=%d, err=%v", count, err)
	}
	all, err := repo.GetTransactions(models.TransactionFilters{IncludeArchived: true})
	if err != nil || len(all) != 5 {
		t.Fatalf("read resulting occurrences: %#v, %v", all, err)
	}
	for index, original := range before {
		if stored := all[3+index]; stored != original {
			t.Errorf("editing changed an existing occurrence: want %#v, got %#v", original, stored)
		}
	}
	for index, date := range []string{"2027-03-15", "2027-03-08", "2027-03-01"} {
		stored := all[index]
		if stored.Date != date || stored.Description != "Weekly subscription" || stored.AmountCents != 1250 ||
			stored.Category != schedule.Category || !stored.IsPaid || stored.Installments != "Recurring: Weekly" ||
			stored.Subcategory != "Services" || stored.PaymentMethod != "Card" || stored.Tags != "Home" {
			t.Errorf("new occurrence does not use the edited rule: %#v", stored)
		}
	}
}

func TestStoppedRuleCanBeEditedThenReactivatedWithoutBackfill(t *testing.T) {
	repo := newTestRepository(t)
	schedule := models.RecurringSchedule{
		UUID: uuid.NewString(), Description: "Rent", AmountCents: 10000,
		StartDate: "2027-01-31", Frequency: "monthly", Category: "Fixed Expenses",
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save schedule: %v", err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-01-31"); err != nil || count != 1 {
		t.Fatalf("generate January: count=%d, err=%v", count, err)
	}
	if err := repo.SoftDeleteRecurringSchedule(schedule.UUID); err != nil {
		t.Fatalf("stop schedule: %v", err)
	}
	now := time.Date(2027, time.March, 12, 12, 0, 0, 0, time.FixedZone("local", -3*60*60))
	schedule.AmountCents = 12000
	schedule.Active = true // Caller-supplied status must not reactivate a stopped rule on edit.
	if err := repo.UpdateRecurringSchedule(schedule, now); err != nil {
		t.Fatalf("edit stopped schedule: %v", err)
	}
	listed, err := repo.ListRecurringSchedules()
	if err != nil || len(listed) != 1 || listed[0].Active || listed[0].AmountCents != 12000 {
		t.Fatalf("expected to list the edited rule as stopped: %#v, %v", listed, err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-03-31"); err != nil || count != 0 {
		t.Fatalf("the edit must not resume a stopped schedule: count=%d, err=%v", count, err)
	}
	if err := repo.ReactivateRecurringSchedule(schedule.UUID, now); err != nil {
		t.Fatalf("reactivate schedule: %v", err)
	}
	if err := repo.ReactivateRecurringSchedule(schedule.UUID, now); err != nil {
		t.Fatalf("retry reactivation: %v", err)
	}
	listed, err = repo.ListRecurringSchedules()
	if err != nil || len(listed) != 1 || !listed[0].Active || listed[0].GenerateFrom != "2027-03-12" || listed[0].StartDate != schedule.StartDate {
		t.Fatalf("expected an active rule that kept its original cadence: %#v, %v", listed, err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-04-30"); err != nil || count != 1 {
		t.Fatalf("generate April without filling February: count=%d, err=%v", count, err)
	}
	transactions, err := repo.GetTransactions(models.TransactionFilters{})
	if err != nil || len(transactions) != 3 || transactions[0].Date != "2027-04-30" ||
		transactions[1].Date != "2027-03-31" || transactions[1].AmountCents != 12000 ||
		transactions[2].Date != "2027-01-31" || transactions[2].AmountCents != 10000 {
		t.Fatalf("unexpected dates or values after reactivating: %#v, %v", transactions, err)
	}
}

func TestRecurringRuleChangesRollBackWhenGenerationFails(t *testing.T) {
	repo := newTestRepository(t)
	schedule := models.RecurringSchedule{
		UUID: uuid.NewString(), Description: "Subscription", AmountCents: 1000,
		StartDate: "2027-01-15", Frequency: "monthly", Category: "Fixed Expenses",
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save schedule: %v", err)
	}
	if _, err := repo.db.Exec(`
		CREATE TRIGGER reject_recurring_generation BEFORE INSERT ON transactions
		WHEN NEW.recurrence_id != '' BEGIN SELECT RAISE(ABORT, 'forced generation failure'); END;
	`); err != nil {
		t.Fatalf("create rollback test trigger: %v", err)
	}
	now := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	schedule.AmountCents = 2000
	if err := repo.UpdateRecurringSchedule(schedule, now); err == nil || !strings.Contains(err.Error(), "forced generation failure") {
		t.Fatalf("expected generation to reject edit: %v", err)
	}
	listed, err := repo.ListRecurringSchedules()
	if err != nil || len(listed) != 1 || listed[0].AmountCents != 1000 || listed[0].GenerateFrom != "" {
		t.Fatalf("failed edit changed the rule: %#v, %v", listed, err)
	}
	if err := repo.SoftDeleteRecurringSchedule(schedule.UUID); err != nil {
		t.Fatalf("stop schedule: %v", err)
	}
	if err := repo.ReactivateRecurringSchedule(schedule.UUID, now); err == nil || !strings.Contains(err.Error(), "forced generation failure") {
		t.Fatalf("expected generation to reject reactivation: %v", err)
	}
	listed, err = repo.ListRecurringSchedules()
	if err != nil || len(listed) != 1 || listed[0].Active || listed[0].GenerateFrom != "" {
		t.Fatalf("failed reactivation changed the rule: %#v, %v", listed, err)
	}
}

func TestReactivatingRecurringRulesRequiresValidEndDateAndCategory(t *testing.T) {
	repo := newTestRepository(t)
	schedule := models.RecurringSchedule{
		UUID: uuid.NewString(), Description: "Expired subscription", AmountCents: 1000,
		StartDate: "2027-01-15", EndDate: "2027-01-31", Frequency: "monthly", Category: "Fixed Expenses",
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save schedule: %v", err)
	}
	if err := repo.SoftDeleteRecurringSchedule(schedule.UUID); err != nil {
		t.Fatalf("stop schedule: %v", err)
	}
	now := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	if err := repo.ReactivateRecurringSchedule(schedule.UUID, now); err == nil || !strings.Contains(err.Error(), "extend the end date") {
		t.Fatalf("expected expired rule to require a new end date, got %v", err)
	}
	schedule.EndDate = ""
	if err := repo.UpdateRecurringSchedule(schedule, now); err != nil {
		t.Fatalf("extend stopped rule: %v", err)
	}
	var categoryID string
	if err := repo.db.QueryRow("SELECT uuid FROM categories WHERE name = ?;", schedule.Category).Scan(&categoryID); err != nil {
		t.Fatalf("read schedule category: %v", err)
	}
	if err := repo.SoftDeleteCategory(categoryID); err != nil {
		t.Fatalf("archive schedule category: %v", err)
	}
	if err := repo.ReactivateRecurringSchedule(schedule.UUID, now); err == nil || !strings.Contains(err.Error(), "choose an active category") {
		t.Fatalf("expected inactive category to block reactivation, got %v", err)
	}
	listed, err := repo.ListRecurringSchedules()
	if err != nil || len(listed) != 1 || listed[0].Active {
		t.Fatalf("invalid reactivation changed the stopped rule: %#v, %v", listed, err)
	}
}

func TestRecurringGenerationCutoffMigratesExistingRules(t *testing.T) {
	repo := newTestRepository(t)
	schedule := models.RecurringSchedule{
		UUID: uuid.NewString(), Description: "Existing rule", AmountCents: 1000,
		StartDate: "2027-01-15", Frequency: "monthly", Category: "Fixed Expenses",
	}
	if err := repo.SaveRecurringSchedule(schedule); err != nil {
		t.Fatalf("save existing rule: %v", err)
	}
	if _, err := repo.db.Exec(`ALTER TABLE recurring_schedules DROP COLUMN generate_from;`); err != nil {
		t.Fatalf("prepare legacy schema: %v", err)
	}
	if err := repo.initTables(); err != nil {
		t.Fatalf("migrate existing database: %v", err)
	}
	listed, err := repo.ListRecurringSchedules()
	if err != nil || len(listed) != 1 || listed[0].UUID != schedule.UUID || listed[0].GenerateFrom != "" {
		t.Fatalf("migration changed an existing rule: %#v, %v", listed, err)
	}
	if count, err := repo.GenerateRecurringTransactions("2027-01-31"); err != nil || count != 1 {
		t.Fatalf("legacy rule did not retain its original cadence: count=%d, err=%v", count, err)
	}
}
