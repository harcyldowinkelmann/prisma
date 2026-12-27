package database

import (
	"prisma/internal/models"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestInstallmentPlansUseStoredGroupAndOrderInstallmentsNumerically(t *testing.T) {
	repo := newTestRepository(t)
	purchase := models.Transaction{
		Description: "Computer", AmountCents: 120000, Date: "2027-01-31", Category: "Fixed Expenses",
	}
	for _, count := range []int{12, 2, 1} {
		if err := repo.SaveInstallmentTransactions(purchase, count); err != nil {
			t.Fatalf("save purchase with %d installments: %v", count, err)
		}
	}
	// Legacy labels alone do not identify a plan.
	saveTestTransaction(t, repo, models.Transaction{
		UUID: uuid.New(), Description: purchase.Description, AmountCents: 10000, Date: purchase.Date,
		Category: purchase.Category, Installments: "1/12", Active: true,
	})
	plans, err := repo.GetInstallmentPlans()
	if err != nil || len(plans) != 2 || plans[0].ID == "" || plans[1].ID == "" || plans[0].ID == plans[1].ID {
		t.Fatalf("expected two distinct stored installment plans: %#v, %v", plans, err)
	}
	var longPlan models.InstallmentPlan
	for _, plan := range plans {
		if len(plan.Installments) == 12 {
			longPlan = plan
		} else if len(plan.Installments) != 2 {
			t.Fatalf("unexpected plan length: %#v", plan)
		}
	}
	if len(longPlan.Installments) != 12 {
		t.Fatal("missing twelve-installment plan")
	}
	for index, installment := range longPlan.Installments {
		if expected := strconv.Itoa(index+1) + "/12"; installment.Installments != expected {
			t.Errorf("expected installment %s, got %s", expected, installment.Installments)
		}
	}
	archivedID := longPlan.Installments[9].UUID
	if err := repo.SoftDeleteTransaction(archivedID.String()); err != nil {
		t.Fatalf("archive a plan installment: %v", err)
	}
	plans, err = repo.GetInstallmentPlans()
	if err != nil {
		t.Fatalf("reload installment plans: %v", err)
	}
	for _, plan := range plans {
		if plan.ID == longPlan.ID {
			if len(plan.Installments) != 12 || plan.Installments[9].UUID != archivedID || plan.Installments[9].Active {
				t.Fatalf("expected archived installment to remain in the plan history: %#v", plan)
			}
			return
		}
	}
	t.Fatal("plan disappeared after archiving an installment")
}

func TestUpdateFutureInstallmentProtectsStatusDateAndPlanHistory(t *testing.T) {
	repo := newTestRepository(t)
	now := time.Date(2027, time.February, 15, 23, 30, 0, 0, time.FixedZone("local", -3*60*60))
	if err := repo.SaveInstallmentTransactions(models.Transaction{
		Description: "Computer", AmountCents: 60000, Date: "2027-01-15", Category: "Fixed Expenses",
	}, 6); err != nil {
		t.Fatalf("save installment plan: %v", err)
	}
	plans, err := repo.GetInstallmentPlans()
	if err != nil || len(plans) != 1 || len(plans[0].Installments) != 6 {
		t.Fatalf("load fixture: %#v, %v", plans, err)
	}
	original := plans[0]
	rows := original.Installments
	if _, err := repo.db.Exec("UPDATE transactions SET is_paid = 1 WHERE uuid = ?;", rows[2].UUID); err != nil {
		t.Fatalf("mark March paid: %v", err)
	}
	if _, err := repo.db.Exec("UPDATE transactions SET reconciled = 1 WHERE uuid = ?;", rows[3].UUID); err != nil {
		t.Fatalf("mark April reconciled while pending: %v", err)
	}
	if err := repo.SoftDeleteTransaction(rows[4].UUID.String()); err != nil {
		t.Fatalf("archive May: %v", err)
	}
	rows[2].IsPaid = true
	rows[3].Reconciled = true
	rows[4].Active = false

	for index, reason := range []string{"past", "today", "paid", "reconciled", "archived"} {
		edit := rows[index]
		edit.AmountCents++
		edit.Date = "2027-06-20"
		edit.IsPaid, edit.Reconciled, edit.Active = false, false, true
		if err := repo.UpdateFutureInstallment(edit, now); err == nil {
			t.Errorf("accepted edit of %s installment", reason)
		}
	}
	eligible := rows[5]
	for _, date := range []string{"2027-02-14", "2027-02-15", "2027-02-30"} {
		edit := eligible
		edit.Date = date
		if err := repo.UpdateFutureInstallment(edit, now); err == nil {
			t.Errorf("accepted invalid new date %s", date)
		}
	}
	badCategory := eligible
	badCategory.Category = "Unknown"
	if err := repo.UpdateFutureInstallment(badCategory, now); err == nil {
		t.Fatal("accepted an unknown category")
	}
	standalone := eligible
	standalone.UUID = uuid.New()
	saveTestTransaction(t, repo, standalone)
	if err := repo.UpdateFutureInstallment(standalone, now); err == nil {
		t.Fatal("accepted an installment label without a stored plan")
	}

	edit := eligible
	edit.Description, edit.AmountCents, edit.Date = "Adjusted installment", 10150, "2027-06-20"
	edit.Category, edit.Subcategory, edit.PaymentMethod, edit.Tags = "Variable Expenses", "Devices", "Card", "work"
	edit.Installments, edit.IsPaid, edit.Reconciled, edit.Active = "99/99", true, true, false
	if err := repo.UpdateFutureInstallment(edit, now); err != nil {
		t.Fatalf("edit the future, pending installment: %v", err)
	}

	plans, err = repo.GetInstallmentPlans()
	if err != nil || len(plans) != 1 || plans[0].ID != original.ID || len(plans[0].Installments) != 6 {
		t.Fatalf("plan identity or membership changed after editing: %#v, %v", plans, err)
	}
	if !slices.Equal(plans[0].Installments[:5], rows[:5]) {
		t.Fatalf("editing changed other installments: %#v", plans[0].Installments[:5])
	}
	edit.Installments, edit.IsPaid, edit.Reconciled, edit.Active = eligible.Installments, eligible.IsPaid, eligible.Reconciled, eligible.Active
	if stored := plans[0].Installments[5]; stored != edit {
		t.Fatalf("expected only editable details to change: %#v", stored)
	}
}

func TestUpdateFutureInstallmentsUpdatesOnlyEligibleFutureInstallments(t *testing.T) {
	repo := newTestRepository(t)
	now := time.Date(2027, time.February, 15, 12, 0, 0, 0, time.UTC)

	// 70001 cents / 7 creates unequal remainder splits so we can verify amounts are preserved.
	if err := repo.SaveInstallmentTransactions(models.Transaction{
		Description: "Laptop", AmountCents: 70001, Date: "2027-01-15", Category: "Fixed Expenses",
	}, 7); err != nil {
		t.Fatalf("save installment plan: %v", err)
	}
	plans, err := repo.GetInstallmentPlans()
	if err != nil || len(plans) != 1 || len(plans[0].Installments) != 7 {
		t.Fatalf("load fixture: %#v, %v", plans, err)
	}
	planID := plans[0].ID
	rows := plans[0].Installments
	if _, err := repo.db.Exec("UPDATE transactions SET is_paid = 1 WHERE uuid = ?;", rows[2].UUID); err != nil {
		t.Fatalf("mark March paid: %v", err)
	}
	if _, err := repo.db.Exec("UPDATE transactions SET reconciled = 1 WHERE uuid = ?;", rows[3].UUID); err != nil {
		t.Fatalf("mark April reconciled: %v", err)
	}
	if err := repo.SoftDeleteTransaction(rows[4].UUID.String()); err != nil {
		t.Fatalf("archive May: %v", err)
	}
	rows[2].IsPaid = true
	rows[3].Reconciled = true
	rows[4].Active = false

	if _, err := repo.UpdateFutureInstallments(planID, "   ", "Variable Expenses", "", "", "", now); err == nil {
		t.Fatal("expected empty description to fail")
	}
	if _, err := repo.UpdateFutureInstallments(planID, "Work Laptop", "Unknown", "", "", "", now); err == nil {
		t.Fatal("expected unknown category to fail")
	}

	updated, err := repo.UpdateFutureInstallments(planID, " Work Laptop ", "Variable Expenses", "Devices", "Credit Card", "work, hardware", now)
	if err != nil || updated != 2 {
		t.Fatalf("expected 2 future installments updated, got %d, %v", updated, err)
	}

	reloaded, err := repo.GetInstallmentPlans()
	if err != nil || len(reloaded) != 1 {
		t.Fatalf("reload plans: %#v, %v", reloaded, err)
	}
	if !slices.Equal(reloaded[0].Installments[:5], rows[:5]) {
		t.Fatalf("bulk edit altered protected installments: %#v", reloaded[0].Installments[:5])
	}
	for _, index := range []int{5, 6} {
		got := reloaded[0].Installments[index]
		want := rows[index]
		want.Description = "Work Laptop"
		want.Category = "Variable Expenses"
		want.Subcategory = "Devices"
		want.PaymentMethod = "Credit Card"
		want.Tags = "work, hardware"
		if got != want {
			t.Fatalf("installment %d mismatch: got %#v, want %#v", index+1, got, want)
		}
	}
}

func TestArchiveRemainingInstallmentsProtectsPaidAndReconciled(t *testing.T) {
	repo := newTestRepository(t)
	if err := repo.SaveInstallmentTransactions(models.Transaction{
		Description: "Camera", AmountCents: 60000, Date: "2027-01-15", Category: "Fixed Expenses",
	}, 6); err != nil {
		t.Fatalf("save installment plan: %v", err)
	}
	plans, err := repo.GetInstallmentPlans()
	if err != nil || len(plans) != 1 {
		t.Fatalf("load fixture: %#v, %v", plans, err)
	}
	planID := plans[0].ID
	rows := plans[0].Installments

	// Row 0: paid, Row 1: reconciled, Row 2: already archived, Rows 3..5: active pending unreconciled.
	if err := repo.SetTransactionPaid(rows[0].UUID.String(), true); err != nil {
		t.Fatalf("mark row 0 paid: %v", err)
	}
	if err := repo.SetTransactionReconciled(rows[1].UUID.String(), true); err != nil {
		t.Fatalf("mark row 1 reconciled: %v", err)
	}
	if err := repo.SoftDeleteTransaction(rows[2].UUID.String()); err != nil {
		t.Fatalf("archive row 2: %v", err)
	}

	archivedCount, err := repo.ArchiveRemainingInstallments(planID)
	if err != nil || archivedCount != 3 {
		t.Fatalf("expected 3 remaining installments archived, got %d, %v", archivedCount, err)
	}

	reloaded, err := repo.GetInstallmentPlans()
	if err != nil || len(reloaded) != 1 || len(reloaded[0].Installments) != 6 {
		t.Fatalf("reload plans: %#v, %v", reloaded, err)
	}
	if !reloaded[0].Installments[0].Active || !reloaded[0].Installments[0].IsPaid {
		t.Fatalf("expected paid installment to remain active: %#v", reloaded[0].Installments[0])
	}
	if !reloaded[0].Installments[1].Active || !reloaded[0].Installments[1].Reconciled {
		t.Fatalf("expected reconciled installment to remain active: %#v", reloaded[0].Installments[1])
	}
	for index := 2; index < 6; index++ {
		if reloaded[0].Installments[index].Active {
			t.Fatalf("expected installment %d to be archived: %#v", index+1, reloaded[0].Installments[index])
		}
	}

	if _, err := repo.ArchiveRemainingInstallments(planID); err == nil {
		t.Fatal("expected archiving again when none remain to fail")
	}
}
