package database

import (
	"prisma/internal/models"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestReservesLifecycleAndRequirements(t *testing.T) {
	repo := newTestRepository(t)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	// Requirement 1: Default Emergency Fund seeded and set to R$ 5,000.00
	overview, err := repo.GetReserveOverview()
	if err != nil {
		t.Fatalf("GetReserveOverview failed: %v", err)
	}
	if len(overview.Reserves) != 1 || overview.Reserves[0].Name != "Emergency Fund" || !overview.Reserves[0].IsDefault {
		t.Fatalf("expected seeded default Emergency Fund, got %+v", overview.Reserves)
	}
	efID := overview.Reserves[0].UUID

	mv, err := repo.AdjustReserveBalance(efID, 500000, "Initial Emergency Fund", now)
	if err != nil {
		t.Fatalf("AdjustReserveBalance initial failed: %v", err)
	}
	if mv.AmountCents != 500000 || mv.BalanceAfterCents != 500000 {
		t.Fatalf("unexpected initial adjustment movement: %+v", mv)
	}

	// Requirement 2: Manual adjustment anytime (e.g. monthly yield -> R$ 5,120.00)
	mv2, err := repo.AdjustReserveBalance(efID, 512000, "Monthly yield", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("AdjustReserveBalance yield failed: %v", err)
	}
	if mv2.AmountCents != 12000 || mv2.BalanceAfterCents != 512000 {
		t.Fatalf("unexpected yield adjustment movement: %+v", mv2)
	}

	// Additional bucket ("caixinha") creation, target update, and archive guard
	moto, err := repo.CreateReserve("Motorcycle Maintenance", 30000, 150000, now)
	if err != nil {
		t.Fatalf("CreateReserve failed: %v", err)
	}
	if err := repo.ArchiveReserve(moto.UUID); err == nil {
		t.Fatal("expected error archiving non-zero reserve")
	}
	if err := repo.ArchiveReserve(efID); err == nil {
		t.Fatal("expected error archiving default Emergency Fund")
	}
	if _, err := repo.AdjustReserveBalance(moto.UUID, 0, "Emptied", now); err != nil {
		t.Fatalf("AdjustReserveBalance zero failed: %v", err)
	}
	if err := repo.ArchiveReserve(moto.UUID); err != nil {
		t.Fatalf("ArchiveReserve zero-balance failed: %v", err)
	}

	// Requirement 3: Transfer from an Incomes item without altering Salary or inflating Paid Expenses
	salaryID := uuid.New()
	if err := repo.SaveTransaction(models.Transaction{
		UUID: salaryID, Description: "Salary", AmountCents: 395142,
		Date: "2026-12-04", Category: "Incomes", IsPaid: true, Active: true,
	}); err != nil {
		t.Fatalf("SaveTransaction salary failed: %v", err)
	}
	if err := repo.SaveTransaction(models.Transaction{
		UUID: uuid.New(), Description: "Bills", AmountCents: 333399,
		Date: "2026-12-10", Category: "Fixed Expenses", IsPaid: true, Active: true,
	}); err != nil {
		t.Fatalf("SaveTransaction bills failed: %v", err)
	}

	if _, err := repo.TransferIncomeToReserve(salaryID.String(), efID, 20000, "Save part of salary", now); err != nil {
		t.Fatalf("TransferIncomeToReserve failed: %v", err)
	}
	// Exceeding remaining salary amount must fail
	if _, err := repo.TransferIncomeToReserve(salaryID.String(), efID, 390000, "Too much", now); err == nil {
		t.Fatal("expected error transferring more than remaining income amount")
	}

	metrics, err := repo.GetFinancialMetrics("2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatalf("GetFinancialMetrics failed: %v", err)
	}
	if metrics.ReceivedIncomeCents != 395142 {
		t.Fatalf("expected Salary intact at 395142, got %d", metrics.ReceivedIncomeCents)
	}
	if metrics.PaidExpensesCents != 333399 {
		t.Fatalf("expected PaidExpenses unaffected at 333399, got %d", metrics.PaidExpensesCents)
	}
	if metrics.ReserveAllocatedCents != 20000 {
		t.Fatalf("expected ReserveAllocatedCents 20000, got %d", metrics.ReserveAllocatedCents)
	}
	// Actual balance = 395142 - 333399 - 20000 = 41743
	if metrics.ActualBalanceCents != 41743 {
		t.Fatalf("expected ActualBalanceCents 41743, got %d", metrics.ActualBalanceCents)
	}

	// Requirement 4: Withdraw from reserve -> clearly tagged paid entry in Incomes, reversed on archive
	withdrawalTx, err := repo.WithdrawFromReserve(efID, 50000, "2027-01-05", "Incomes", "Emergency Car Repair", "Used reserve", now)
	if err != nil {
		t.Fatalf("WithdrawFromReserve failed: %v", err)
	}
	if withdrawalTx.ReserveSource != efID || !withdrawalTx.IsPaid || withdrawalTx.Category != "Incomes" {
		t.Fatalf("unexpected withdrawal transaction: %+v", withdrawalTx)
	}

	// Income report for Jan 2027 must NOT count reserve withdrawal as earned income
	incomeReport, err := repo.GetIncomeReport("2027-01-01", "2027-01-31")
	if err != nil {
		t.Fatalf("GetIncomeReport failed: %v", err)
	}
	if incomeReport.TotalExpensesCents != 0 {
		t.Fatalf("expected IncomeReport to exclude reserve withdrawals, got %d", incomeReport.TotalExpensesCents)
	}

	// Reserve balance after +500000 +12000 +20000 -50000 = 482000
	overview, err = repo.GetReserveOverview()
	if err != nil {
		t.Fatalf("GetReserveOverview failed: %v", err)
	}
	if overview.TotalBalanceCents != 482000 {
		t.Fatalf("expected reserve balance 482000, got %d", overview.TotalBalanceCents)
	}

	// Archiving the withdrawal refunds +50000 -> 532000
	if err := repo.SoftDeleteTransaction(withdrawalTx.UUID.String()); err != nil {
		t.Fatalf("SoftDeleteTransaction withdrawal failed: %v", err)
	}
	overview, _ = repo.GetReserveOverview()
	if overview.TotalBalanceCents != 532000 {
		t.Fatalf("expected reserve balance 532000 after archiving withdrawal, got %d", overview.TotalBalanceCents)
	}

	// Restoring re-deducts -50000 -> 482000
	if err := repo.RestoreTransaction(withdrawalTx.UUID.String()); err != nil {
		t.Fatalf("RestoreTransaction withdrawal failed: %v", err)
	}
	overview, _ = repo.GetReserveOverview()
	if overview.TotalBalanceCents != 482000 {
		t.Fatalf("expected reserve balance 482000 after restoring withdrawal, got %d", overview.TotalBalanceCents)
	}
}

func TestReserveAutoMonthCloseAndRetroactiveAdjustment(t *testing.T) {
	repo := newTestRepository(t)
	if err := repo.SetReserveAutoSweep(true, "2026-12"); err != nil {
		t.Fatalf("SetReserveAutoSweep failed: %v", err)
	}
	overview, err := repo.GetReserveOverview()
	if err != nil {
		t.Fatalf("GetReserveOverview failed: %v", err)
	}
	efID := overview.Reserves[0].UUID

	// Set starting Emergency Fund to R$ 5,000.00
	if _, err := repo.AdjustReserveBalance(efID, 500000, "Initial", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("AdjustReserveBalance failed: %v", err)
	}

	// December 2026: Salary 3951.42 - Expenses 3333.99 = 617.43 surplus
	if err := repo.SaveTransaction(models.Transaction{
		UUID: uuid.New(), Description: "Salary", AmountCents: 395142,
		Date: "2026-12-04", Category: "Incomes", IsPaid: true, Active: true,
	}); err != nil {
		t.Fatalf("SaveTransaction salary failed: %v", err)
	}
	if err := repo.SaveTransaction(models.Transaction{
		UUID: uuid.New(), Description: "December Bills", AmountCents: 333399,
		Date: "2026-12-15", Category: "Fixed Expenses", IsPaid: true, Active: true,
	}); err != nil {
		t.Fatalf("SaveTransaction bills failed: %v", err)
	}

	// Month rolls over to January 2027 -> automatic month close sweeps +61743
	closed, err := repo.ReconcileClosedMonths(time.Date(2027, 1, 1, 0, 5, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ReconcileClosedMonths failed: %v", err)
	}
	if len(closed) != 1 || closed[0].Month != "2026-12" || closed[0].DeltaCents != 61743 {
		t.Fatalf("expected 2026-12 close of 61743, got %+v", closed)
	}

	overview, _ = repo.GetReserveOverview()
	if overview.TotalBalanceCents != 561743 {
		t.Fatalf("expected Emergency Fund 561743 after month close, got %d", overview.TotalBalanceCents)
	}

	// Requirement 5 (retroactive): User remembers a forgotten R$ 80.00 dinner on 2026-12-30
	dinnerID := uuid.New()
	if err := repo.SaveTransaction(models.Transaction{
		UUID: dinnerID, Description: "Forgotten Dinner", AmountCents: 8000,
		Date: "2026-12-30", Category: "Variable Expenses", IsPaid: true, Active: true,
	}); err != nil {
		t.Fatalf("SaveTransaction forgotten dinner failed: %v", err)
	}

	overview, _ = repo.GetReserveOverview()
	if overview.TotalBalanceCents != 553743 {
		t.Fatalf("expected Emergency Fund automatically reduced by 8000 to 553743, got %d", overview.TotalBalanceCents)
	}

	// Archiving that forgotten dinner refunds +8000 back to 561743
	if err := repo.SoftDeleteTransaction(dinnerID.String()); err != nil {
		t.Fatalf("SoftDeleteTransaction dinner failed: %v", err)
	}
	overview, _ = repo.GetReserveOverview()
	if overview.TotalBalanceCents != 561743 {
		t.Fatalf("expected Emergency Fund restored to 561743 after archiving dinner, got %d", overview.TotalBalanceCents)
	}

	// Safety cap: A huge forgotten expense (R$ 1,000.00) only claws back the R$ 617.43 swept from Dec,
	// protecting the user's original R$ 5,000.00 Emergency Fund!
	if err := repo.SaveTransaction(models.Transaction{
		UUID: uuid.New(), Description: "Huge Forgotten Expense", AmountCents: 100000,
		Date: "2026-12-29", Category: "Variable Expenses", IsPaid: true, Active: true,
	}); err != nil {
		t.Fatalf("SaveTransaction huge expense failed: %v", err)
	}
	overview, _ = repo.GetReserveOverview()
	if overview.TotalBalanceCents != 500000 {
		t.Fatalf("expected Emergency Fund protected at 500000, got %d", overview.TotalBalanceCents)
	}

	// Backup & Restore round-trip preserves reserves, movements, and closed months
	backup, err := repo.BuildBackup(time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("BuildBackup failed: %v", err)
	}
	if len(backup.Reserves) == 0 || len(backup.ReserveMovements) == 0 || len(backup.ReserveClosedMonths) == 0 {
		t.Fatalf("expected reserve data in backup: reserves=%d movements=%d closed=%d",
			len(backup.Reserves), len(backup.ReserveMovements), len(backup.ReserveClosedMonths))
	}

	restoredRepo := newTestRepository(t)
	if err := restoredRepo.RestoreBackup(backup); err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	restoredOverview, err := restoredRepo.GetReserveOverview()
	if err != nil {
		t.Fatalf("GetReserveOverview after restore failed: %v", err)
	}
	if restoredOverview.TotalBalanceCents != 500000 || len(restoredOverview.ClosedMonths) != 1 {
		t.Fatalf("unexpected restored reserve overview: %+v", restoredOverview)
	}
}
