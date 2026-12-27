package database

import (
	"database/sql"
	"fmt"
	"prisma/internal/models"
	"slices"
	"strings"
	"time"
)

// GetInstallmentPlans returns the original plans with their active and archived installments.
func (r *Repository) GetInstallmentPlans() ([]models.InstallmentPlan, error) {
	rows, err := r.db.Query(`
		SELECT ` + transactionColumns + `, installment_group
		FROM transactions
		WHERE installment_group <> ''
		ORDER BY installment_group, CAST(installments AS INTEGER), date, uuid;
	`)
	if err != nil {
		return nil, fmt.Errorf("error loading installment plans: %w", err)
	}
	defer rows.Close()

	plans := []models.InstallmentPlan{}
	for rows.Next() {
		var groupID string
		installment, err := scanTransaction(rows, &groupID)
		if err != nil {
			return nil, fmt.Errorf("error reading a plan installment: %w", err)
		}
		if len(plans) == 0 || plans[len(plans)-1].ID != groupID {
			plans = append(plans, models.InstallmentPlan{ID: groupID})
		}
		plan := &plans[len(plans)-1]
		plan.Installments = append(plan.Installments, installment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading installment plans: %w", err)
	}
	slices.SortStableFunc(plans, func(a, b models.InstallmentPlan) int {
		return strings.Compare(b.Installments[0].Date, a.Installments[0].Date)
	})
	return plans, nil
}

// UpdateFutureInstallment edits an unpaid, unreconciled installment without changing its plan or status.
func (r *Repository) UpdateFutureInstallment(installment models.Transaction, now time.Time) error {
	description := strings.TrimSpace(installment.Description)
	if description == "" {
		return fmt.Errorf("installment description is required")
	}
	if err := validateAmountCents(installment.AmountCents); err != nil {
		return err
	}
	if _, err := time.Parse("2006-01-02", installment.Date); err != nil {
		return fmt.Errorf("invalid installment date: %w", err)
	}
	today := now.Format("2006-01-02")
	if installment.Date <= today {
		return fmt.Errorf("choose an installment date after today")
	}

	// Apply the status check and update together so a payment or reconciliation cannot be overwritten.
	result, err := r.db.Exec(`
		UPDATE transactions
		SET description = :description, amount_cents = :amount_cents, date = :date, category = :category,
		    subcategory = :subcategory, payment_method = :payment_method, tags = :tags, notified_at = ''
		WHERE uuid = :uuid
		  AND installment_group <> ''
		  AND active = 1 AND is_paid = 0 AND reconciled = 0 AND date > :today
		  AND EXISTS (SELECT 1 FROM categories WHERE name = :category AND active = 1);
	`, sql.Named("uuid", installment.UUID), sql.Named("description", description),
		sql.Named("amount_cents", installment.AmountCents), sql.Named("date", installment.Date),
		sql.Named("category", installment.Category), sql.Named("subcategory", installment.Subcategory),
		sql.Named("payment_method", installment.PaymentMethod), sql.Named("tags", installment.Tags), sql.Named("today", today))
	if err != nil {
		return fmt.Errorf("error updating installment: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("error verifying updated installment: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("the installment is no longer editable, or the selected category is inactive")
	}
	return nil
}

// UpdateFutureInstallments applies shared metadata changes to all future active,
// pending, unreconciled installments of a plan without changing amounts, dates, or statuses.
func (r *Repository) UpdateFutureInstallments(planID, description, category, subcategory, paymentMethod, tags string, now time.Time) (int, error) {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return 0, fmt.Errorf("installment plan ID is required")
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return 0, fmt.Errorf("installment description is required")
	}
	category = strings.TrimSpace(category)
	subcategory = strings.TrimSpace(subcategory)
	paymentMethod = strings.TrimSpace(paymentMethod)
	tags = strings.TrimSpace(tags)
	today := now.Format("2006-01-02")

	result, err := r.db.Exec(`
		UPDATE transactions
		SET description = :description, category = :category,
		    subcategory = :subcategory, payment_method = :payment_method,
		    tags = :tags, notified_at = ''
		WHERE installment_group = :plan_id
		  AND active = 1 AND is_paid = 0 AND reconciled = 0 AND date > :today
		  AND EXISTS (SELECT 1 FROM categories WHERE name = :category AND active = 1);
	`, sql.Named("plan_id", planID), sql.Named("description", description),
		sql.Named("category", category), sql.Named("subcategory", subcategory),
		sql.Named("payment_method", paymentMethod), sql.Named("tags", tags),
		sql.Named("today", today))
	if err != nil {
		return 0, fmt.Errorf("error updating future installments: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("error verifying updated installments: %w", err)
	}
	if rowsAffected == 0 {
		return 0, fmt.Errorf("no editable future installments found, or the selected category is inactive")
	}
	return int(rowsAffected), nil
}

// ArchiveRemainingInstallments archives all active, pending, unreconciled installments of a plan,
// keeping paid and reconciled installments untouched.
func (r *Repository) ArchiveRemainingInstallments(planID string) (int, error) {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return 0, fmt.Errorf("installment plan ID is required")
	}
	result, err := r.db.Exec(`
		UPDATE transactions
		SET active = 0
		WHERE installment_group = ?
		  AND active = 1 AND is_paid = 0 AND reconciled = 0;
	`, planID)
	if err != nil {
		return 0, fmt.Errorf("error archiving remaining installments: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("error verifying archived installments: %w", err)
	}
	if rowsAffected == 0 {
		return 0, fmt.Errorf("no active pending unreconciled installments found to archive")
	}
	return int(rowsAffected), nil
}
