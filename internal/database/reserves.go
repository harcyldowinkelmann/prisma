package database

import (
	"database/sql"
	"fmt"
	"prisma/internal/models"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	reserveAutoSweepEnabledKey   = "reserve_auto_sweep_enabled"
	reserveAutoSweepFromMonthKey = "reserve_auto_sweep_from_month"
	defaultReserveName           = "Emergency Fund"
)

func (r *Repository) initReserveTables() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS reserves (
			uuid TEXT PRIMARY KEY,
			name TEXT UNIQUE NOT NULL,
			balance_cents INTEGER NOT NULL DEFAULT 0,
			target_cents INTEGER NOT NULL DEFAULT 0,
			is_default INTEGER NOT NULL DEFAULT 0,
			active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS reserve_movements (
			uuid TEXT PRIMARY KEY,
			reserve_uuid TEXT NOT NULL,
			type TEXT NOT NULL,
			amount_cents INTEGER NOT NULL,
			balance_after_cents INTEGER NOT NULL,
			date TEXT NOT NULL,
			month TEXT NOT NULL DEFAULT '',
			transaction_uuid TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS reserve_closed_months (
			month TEXT PRIMARY KEY,
			reserve_uuid TEXT NOT NULL,
			swept_cents INTEGER NOT NULL DEFAULT 0,
			closed_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_reserve_movements_reserve ON reserve_movements(reserve_uuid, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_reserve_movements_month ON reserve_movements(month, type);`,
		`CREATE INDEX IF NOT EXISTS idx_reserve_movements_tx ON reserve_movements(transaction_uuid) WHERE transaction_uuid != '';`,
	}
	for _, query := range queries {
		if _, err := r.db.Exec(query); err != nil {
			return fmt.Errorf("error initializing reserve schema: %w", err)
		}
	}

	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM reserves;").Scan(&count); err != nil {
		return fmt.Errorf("error counting reserves: %w", err)
	}
	if count == 0 {
		nowUTC := time.Now().UTC().Format(time.RFC3339)
		if _, err := r.db.Exec(
			`INSERT INTO reserves (uuid, name, balance_cents, target_cents, is_default, active, created_at)
			 VALUES (?, ?, 0, 0, 1, 1, ?);`,
			uuid.New().String(), defaultReserveName, nowUTC,
		); err != nil {
			return fmt.Errorf("error seeding default reserve: %w", err)
		}
	}

	if _, err := r.db.Exec(
		"INSERT INTO app_settings (key, value) VALUES (?, 'true') ON CONFLICT(key) DO NOTHING;",
		reserveAutoSweepEnabledKey,
	); err != nil {
		return fmt.Errorf("error seeding reserve auto-sweep setting: %w", err)
	}
	if _, err := r.db.Exec(
		"INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING;",
		reserveAutoSweepFromMonthKey,
		time.Now().Format("2006-01"),
	); err != nil {
		return fmt.Errorf("error seeding reserve auto-sweep start month: %w", err)
	}
	return nil
}

func (r *Repository) ensureDefaultReserveExists() error {
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM reserves WHERE active = 1;").Scan(&count); err != nil {
		return fmt.Errorf("error checking reserves: %w", err)
	}
	if count > 0 {
		return nil
	}
	_, err := r.db.Exec(
		`INSERT INTO reserves (uuid, name, balance_cents, target_cents, is_default, active, created_at)
		 VALUES (?, ?, 0, 0, 1, 1, ?);`,
		uuid.New().String(), defaultReserveName, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("error ensuring default reserve: %w", err)
	}
	return nil
}

func validateReserveBalanceCents(balanceCents int64) error {
	if balanceCents < 0 {
		return fmt.Errorf("reserve amount cannot be negative")
	}
	if balanceCents > models.MaxSafeAmountCents {
		return fmt.Errorf("reserve amount exceeds the maximum exact supported value")
	}
	return nil
}

func (r *Repository) getReserveAutoSweepSettings() (bool, string, error) {
	enabled := true
	var rawEnabled string
	err := r.db.QueryRow("SELECT value FROM app_settings WHERE key = ?;", reserveAutoSweepEnabledKey).Scan(&rawEnabled)
	if err != nil && err != sql.ErrNoRows {
		return false, "", fmt.Errorf("error reading reserve auto-sweep setting: %w", err)
	}
	if err == nil {
		parsed, parseErr := strconv.ParseBool(rawEnabled)
		if parseErr == nil {
			enabled = parsed
		}
	}

	fromMonth := time.Now().Format("2006-01")
	var rawFromMonth string
	err = r.db.QueryRow("SELECT value FROM app_settings WHERE key = ?;", reserveAutoSweepFromMonthKey).Scan(&rawFromMonth)
	if err != nil && err != sql.ErrNoRows {
		return false, "", fmt.Errorf("error reading reserve auto-sweep start month: %w", err)
	}
	if err == nil && isValidMonthString(rawFromMonth) {
		fromMonth = rawFromMonth
	}

	return enabled, fromMonth, nil
}

func isValidMonthString(month string) bool {
	if len(month) != 7 {
		return false
	}
	_, err := time.Parse("2006-01", month)
	return err == nil
}

// SetReserveAutoSweep configures automatic end-of-month surplus transfers.
func (r *Repository) SetReserveAutoSweep(enabled bool, fromMonth string) error {
	fromMonth = strings.TrimSpace(fromMonth)
	if fromMonth != "" && !isValidMonthString(fromMonth) {
		return fmt.Errorf("invalid month format %q: expected YYYY-MM", fromMonth)
	}

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("error starting reserve settings update: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value;`,
		reserveAutoSweepEnabledKey,
		strconv.FormatBool(enabled),
	); err != nil {
		return fmt.Errorf("error updating reserve auto-sweep setting: %w", err)
	}
	if fromMonth != "" {
		if _, err := tx.Exec(
			`INSERT INTO app_settings (key, value) VALUES (?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value;`,
			reserveAutoSweepFromMonthKey,
			fromMonth,
		); err != nil {
			return fmt.Errorf("error updating reserve auto-sweep start month: %w", err)
		}
	}
	return tx.Commit()
}

// GetReserveOverview returns all active reserves, recent movements, runway estimate, and income transfer totals.
func (r *Repository) GetReserveOverview() (models.ReserveOverview, error) {
	if err := r.ensureDefaultReserveExists(); err != nil {
		return models.ReserveOverview{}, err
	}
	overview := models.ReserveOverview{
		Reserves:            []models.Reserve{},
		Movements:           []models.ReserveMovement{},
		ClosedMonths:        []models.ReserveClosedMonth{},
		IncomeTransfersByTx: map[string]int64{},
	}

	var err error
	overview.AutoSweepEnabled, overview.AutoSweepFromMonth, err = r.getReserveAutoSweepSettings()
	if err != nil {
		return overview, err
	}

	rows, err := r.db.Query(`
		SELECT uuid, name, balance_cents, target_cents, is_default, active, created_at
		FROM reserves
		WHERE active = 1
		ORDER BY is_default DESC, created_at ASC, name ASC;
	`)
	if err != nil {
		return overview, fmt.Errorf("error loading reserves: %w", err)
	}
	for rows.Next() {
		var reserve models.Reserve
		if err := rows.Scan(
			&reserve.UUID, &reserve.Name, &reserve.BalanceCents,
			&reserve.TargetCents, &reserve.IsDefault, &reserve.Active, &reserve.CreatedAt,
		); err != nil {
			rows.Close()
			return overview, fmt.Errorf("error scanning reserve: %w", err)
		}
		overview.Reserves = append(overview.Reserves, reserve)
		overview.TotalBalanceCents += reserve.BalanceCents
	}
	if err := closeRows(rows, "reserves"); err != nil {
		return overview, err
	}

	movementRows, err := r.db.Query(`
		SELECT m.uuid, m.reserve_uuid, COALESCE(r.name, ''), m.type, m.amount_cents,
		       m.balance_after_cents, m.date, m.month, m.transaction_uuid, m.note, m.created_at
		FROM reserve_movements m
		LEFT JOIN reserves r ON r.uuid = m.reserve_uuid
		ORDER BY m.created_at DESC, m.rowid DESC
		LIMIT 100;
	`)
	if err != nil {
		return overview, fmt.Errorf("error loading reserve movements: %w", err)
	}
	for movementRows.Next() {
		var movement models.ReserveMovement
		if err := movementRows.Scan(
			&movement.UUID, &movement.ReserveUUID, &movement.ReserveName,
			&movement.Type, &movement.AmountCents, &movement.BalanceAfterCents,
			&movement.Date, &movement.Month, &movement.TransactionUUID,
			&movement.Note, &movement.CreatedAt,
		); err != nil {
			movementRows.Close()
			return overview, fmt.Errorf("error scanning reserve movement: %w", err)
		}
		overview.Movements = append(overview.Movements, movement)
	}
	if err := closeRows(movementRows, "reserve movements"); err != nil {
		return overview, err
	}

	closedRows, err := r.db.Query(`
		SELECT month, reserve_uuid, swept_cents, closed_at
		FROM reserve_closed_months
		ORDER BY month DESC;
	`)
	if err != nil {
		return overview, fmt.Errorf("error loading closed months: %w", err)
	}
	for closedRows.Next() {
		var closed models.ReserveClosedMonth
		if err := closedRows.Scan(&closed.Month, &closed.ReserveUUID, &closed.SweptCents, &closed.ClosedAt); err != nil {
			closedRows.Close()
			return overview, fmt.Errorf("error scanning closed month: %w", err)
		}
		overview.ClosedMonths = append(overview.ClosedMonths, closed)
	}
	if err := closeRows(closedRows, "closed months"); err != nil {
		return overview, err
	}

	transferRows, err := r.db.Query(`
		SELECT transaction_uuid, COALESCE(SUM(amount_cents), 0)
		FROM reserve_movements
		WHERE type = 'income_transfer' AND transaction_uuid != ''
		GROUP BY transaction_uuid;
	`)
	if err != nil {
		return overview, fmt.Errorf("error loading income transfers: %w", err)
	}
	for transferRows.Next() {
		var txID string
		var totalCents int64
		if err := transferRows.Scan(&txID, &totalCents); err != nil {
			transferRows.Close()
			return overview, fmt.Errorf("error scanning income transfers: %w", err)
		}
		if totalCents > 0 {
			overview.IncomeTransfersByTx[txID] = totalCents
		}
	}
	if err := closeRows(transferRows, "income transfers"); err != nil {
		return overview, err
	}

	avgExpense, err := r.calculateAverageMonthlyExpenseCents()
	if err != nil {
		return overview, err
	}
	overview.AverageMonthlyExpenseCents = avgExpense
	if avgExpense > 0 && overview.TotalBalanceCents > 0 {
		overview.RunwayMonths = float64(overview.TotalBalanceCents) / float64(avgExpense)
	}

	return overview, nil
}

func (r *Repository) calculateAverageMonthlyExpenseCents() (int64, error) {
	rows, err := r.db.Query(`
		SELECT SUBSTR(t.date, 1, 7) AS month_key, COALESCE(SUM(t.amount_cents), 0)
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1 AND t.is_paid = 1 AND c.type = -1
		GROUP BY month_key
		HAVING SUM(t.amount_cents) > 0
		ORDER BY month_key DESC
		LIMIT 3;
	`)
	if err != nil {
		return 0, fmt.Errorf("error calculating average monthly expenses: %w", err)
	}
	var total int64
	var count int64
	for rows.Next() {
		var monthKey string
		var monthTotal int64
		if err := rows.Scan(&monthKey, &monthTotal); err != nil {
			rows.Close()
			return 0, fmt.Errorf("error scanning monthly expenses: %w", err)
		}
		total += monthTotal
		count++
	}
	if err := closeRows(rows, "monthly expenses"); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, nil
	}
	return total / count, nil
}

// CreateReserve creates an additional savings bucket/reserve with an optional initial balance and target.
func (r *Repository) CreateReserve(name string, initialBalanceCents, targetCents int64, now time.Time) (models.Reserve, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return models.Reserve{}, fmt.Errorf("reserve name is required")
	}
	if err := validateReserveBalanceCents(initialBalanceCents); err != nil {
		return models.Reserve{}, err
	}
	if err := validateReserveBalanceCents(targetCents); err != nil {
		return models.Reserve{}, fmt.Errorf("reserve target cannot be negative")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return models.Reserve{}, fmt.Errorf("error starting reserve creation: %w", err)
	}
	defer tx.Rollback()

	var existing int
	if err := tx.QueryRow("SELECT COUNT(*) FROM reserves WHERE LOWER(name) = LOWER(?);", name).Scan(&existing); err != nil {
		return models.Reserve{}, fmt.Errorf("error checking existing reserves: %w", err)
	}
	if existing > 0 {
		return models.Reserve{}, fmt.Errorf("a reserve named %q already exists", name)
	}

	nowUTC := now.UTC().Format(time.RFC3339)
	reserve := models.Reserve{
		UUID:         uuid.New().String(),
		Name:         name,
		BalanceCents: initialBalanceCents,
		TargetCents:  targetCents,
		IsDefault:    false,
		Active:       true,
		CreatedAt:    nowUTC,
	}
	if _, err := tx.Exec(
		`INSERT INTO reserves (uuid, name, balance_cents, target_cents, is_default, active, created_at)
		 VALUES (?, ?, ?, ?, 0, 1, ?);`,
		reserve.UUID, reserve.Name, reserve.BalanceCents, reserve.TargetCents, reserve.CreatedAt,
	); err != nil {
		return models.Reserve{}, fmt.Errorf("error creating reserve: %w", err)
	}

	if initialBalanceCents > 0 {
		if _, err := insertReserveMovementTx(tx, models.ReserveMovement{
			ReserveUUID:       reserve.UUID,
			ReserveName:       reserve.Name,
			Type:              "initial_balance",
			AmountCents:       initialBalanceCents,
			BalanceAfterCents: initialBalanceCents,
			Date:              now.Format("2006-01-02"),
			Month:             now.Format("2006-01"),
			Note:              "Initial reserve balance",
			CreatedAt:         nowUTC,
		}); err != nil {
			return models.Reserve{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return models.Reserve{}, fmt.Errorf("error committing reserve creation: %w", err)
	}
	return reserve, nil
}

// UpdateReserve renames a reserve and/or updates its savings target.
func (r *Repository) UpdateReserve(reserveUUID, name string, targetCents int64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("reserve name is required")
	}
	if err := validateReserveBalanceCents(targetCents); err != nil {
		return fmt.Errorf("reserve target cannot be negative")
	}

	var conflict int
	if err := r.db.QueryRow(
		"SELECT COUNT(*) FROM reserves WHERE LOWER(name) = LOWER(?) AND uuid != ?;",
		name, reserveUUID,
	).Scan(&conflict); err != nil {
		return fmt.Errorf("error checking reserve name conflict: %w", err)
	}
	if conflict > 0 {
		return fmt.Errorf("a reserve named %q already exists", name)
	}

	res, err := r.db.Exec(
		"UPDATE reserves SET name = ?, target_cents = ? WHERE uuid = ? AND active = 1;",
		name, targetCents, reserveUUID,
	)
	if err != nil {
		return fmt.Errorf("error updating reserve: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil || affected == 0 {
		return fmt.Errorf("no active reserve found with UUID: %s", reserveUUID)
	}
	return nil
}

// ArchiveReserve archives a non-default reserve whose balance is zero.
func (r *Repository) ArchiveReserve(reserveUUID string) error {
	var isDefault bool
	var balanceCents int64
	err := r.db.QueryRow(
		"SELECT is_default, balance_cents FROM reserves WHERE uuid = ? AND active = 1;",
		reserveUUID,
	).Scan(&isDefault, &balanceCents)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no active reserve found with UUID: %s", reserveUUID)
	}
	if err != nil {
		return fmt.Errorf("error inspecting reserve: %w", err)
	}
	if isDefault {
		return fmt.Errorf("the default Emergency Fund reserve cannot be archived")
	}
	if balanceCents > 0 {
		return fmt.Errorf("withdraw or set the reserve balance to zero before archiving it")
	}

	if _, err := r.db.Exec("UPDATE reserves SET active = 0 WHERE uuid = ?;", reserveUUID); err != nil {
		return fmt.Errorf("error archiving reserve: %w", err)
	}
	return nil
}

// AdjustReserveBalance manually sets a reserve to a new balance and records the delta in history.
func (r *Repository) AdjustReserveBalance(reserveUUID string, newBalanceCents int64, note string, now time.Time) (models.ReserveMovement, error) {
	if err := validateReserveBalanceCents(newBalanceCents); err != nil {
		return models.ReserveMovement{}, err
	}

	tx, err := r.db.Begin()
	if err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error starting reserve adjustment: %w", err)
	}
	defer tx.Rollback()

	var reserveName string
	var currentBalance int64
	err = tx.QueryRow(
		"SELECT name, balance_cents FROM reserves WHERE uuid = ? AND active = 1;",
		reserveUUID,
	).Scan(&reserveName, &currentBalance)
	if err == sql.ErrNoRows {
		return models.ReserveMovement{}, fmt.Errorf("no active reserve found with UUID: %s", reserveUUID)
	}
	if err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error loading reserve: %w", err)
	}

	delta := newBalanceCents - currentBalance
	if delta == 0 {
		return models.ReserveMovement{}, fmt.Errorf("the new balance is already equal to the current balance")
	}

	if _, err := tx.Exec("UPDATE reserves SET balance_cents = ? WHERE uuid = ?;", newBalanceCents, reserveUUID); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error updating reserve balance: %w", err)
	}

	trimmedNote := strings.TrimSpace(note)
	if trimmedNote == "" {
		if currentBalance == 0 && newBalanceCents > 0 {
			trimmedNote = "Initial reserve balance"
		} else {
			trimmedNote = "Manual balance adjustment"
		}
	}

	movement, err := insertReserveMovementTx(tx, models.ReserveMovement{
		ReserveUUID:       reserveUUID,
		ReserveName:       reserveName,
		Type:              "adjustment",
		AmountCents:       delta,
		BalanceAfterCents: newBalanceCents,
		Date:              now.Format("2006-01-02"),
		Month:             now.Format("2006-01"),
		Note:              trimmedNote,
		CreatedAt:         now.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return models.ReserveMovement{}, err
	}

	if err := tx.Commit(); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error committing reserve adjustment: %w", err)
	}
	return movement, nil
}

// TransferIncomeToReserve allocates an amount from a paid income transaction into a reserve
// without altering the income transaction's original value or inflating expenses.
func (r *Repository) TransferIncomeToReserve(transactionUUID, reserveUUID string, amountCents int64, note string, now time.Time) (models.ReserveMovement, error) {
	if err := validateAmountCents(amountCents); err != nil {
		return models.ReserveMovement{}, err
	}

	tx, err := r.db.Begin()
	if err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error starting income transfer: %w", err)
	}
	defer tx.Rollback()

	var (
		txDesc        string
		txAmountCents int64
		txDate        string
		txIsPaid      bool
		txActive      bool
		catType       int
	)
	err = tx.QueryRow(`
		SELECT t.description, t.amount_cents, t.date, t.is_paid, t.active, c.type
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.uuid = ?;
	`, transactionUUID).Scan(&txDesc, &txAmountCents, &txDate, &txIsPaid, &txActive, &catType)
	if err == sql.ErrNoRows {
		return models.ReserveMovement{}, fmt.Errorf("income transaction not found")
	}
	if err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error loading income transaction: %w", err)
	}
	if !txActive || catType != 1 {
		return models.ReserveMovement{}, fmt.Errorf("only active income transactions can be transferred to a reserve")
	}
	if !txIsPaid {
		return models.ReserveMovement{}, fmt.Errorf("mark this income as received before transferring it to a reserve")
	}

	var alreadyTransferred int64
	if err := tx.QueryRow(
		"SELECT COALESCE(SUM(amount_cents), 0) FROM reserve_movements WHERE type = 'income_transfer' AND transaction_uuid = ?;",
		transactionUUID,
	).Scan(&alreadyTransferred); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error checking prior income transfers: %w", err)
	}
	remainingAllowed := txAmountCents - alreadyTransferred
	if amountCents > remainingAllowed {
		return models.ReserveMovement{}, fmt.Errorf("transfer amount exceeds the remaining amount of %q", txDesc)
	}

	reserveUUID, reserveName, currentBalance, err := resolveReserveTx(tx, reserveUUID)
	if err != nil {
		return models.ReserveMovement{}, err
	}
	newBalance := currentBalance + amountCents
	if err := validateReserveBalanceCents(newBalance); err != nil {
		return models.ReserveMovement{}, err
	}
	if _, err := tx.Exec("UPDATE reserves SET balance_cents = ? WHERE uuid = ?;", newBalance, reserveUUID); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error updating reserve balance: %w", err)
	}

	txMonth := monthFromDate(txDate)
	trimmedNote := strings.TrimSpace(note)
	if trimmedNote == "" {
		trimmedNote = fmt.Sprintf("Transfer from %s", txDesc)
	}

	movement, err := insertReserveMovementTx(tx, models.ReserveMovement{
		ReserveUUID:       reserveUUID,
		ReserveName:       reserveName,
		Type:              "income_transfer",
		AmountCents:       amountCents,
		BalanceAfterCents: newBalance,
		Date:              txDate,
		Month:             txMonth,
		TransactionUUID:   transactionUUID,
		Note:              trimmedNote,
		CreatedAt:         now.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return models.ReserveMovement{}, err
	}

	// If this income belongs to an already-closed month, reconcile the closed-month sweep so it is not double-counted.
	if _, err := reconcileClosedMonthTx(tx, txMonth, fmt.Sprintf("Manual transfer from %s", txDesc), now); err != nil {
		return models.ReserveMovement{}, err
	}

	if err := tx.Commit(); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error committing income transfer: %w", err)
	}
	return movement, nil
}

// WithdrawFromReserve deducts an amount from a reserve and creates a clearly tagged paid transaction in an Incomes column.
func (r *Repository) WithdrawFromReserve(reserveUUID string, amountCents int64, date, categoryName, description, note string, now time.Time) (models.Transaction, error) {
	if err := validateAmountCents(amountCents); err != nil {
		return models.Transaction{}, err
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return models.Transaction{}, fmt.Errorf("invalid withdrawal date %q", date)
	}

	tx, err := r.db.Begin()
	if err != nil {
		return models.Transaction{}, fmt.Errorf("error starting reserve withdrawal: %w", err)
	}
	defer tx.Rollback()

	reserveUUID, reserveName, currentBalance, err := resolveReserveTx(tx, reserveUUID)
	if err != nil {
		return models.Transaction{}, err
	}
	if amountCents > currentBalance {
		return models.Transaction{}, fmt.Errorf("withdrawal amount exceeds the available balance in %q", reserveName)
	}

	resolvedCategory, err := resolveIncomeCategoryTx(tx, categoryName)
	if err != nil {
		return models.Transaction{}, err
	}

	trimmedDesc := strings.TrimSpace(description)
	if trimmedDesc == "" {
		trimmedDesc = fmt.Sprintf("Withdrawal from %s", reserveName)
	}
	trimmedNote := strings.TrimSpace(note)
	if trimmedNote == "" {
		trimmedNote = trimmedDesc
	}

	newBalance := currentBalance - amountCents
	if _, err := tx.Exec("UPDATE reserves SET balance_cents = ? WHERE uuid = ?;", newBalance, reserveUUID); err != nil {
		return models.Transaction{}, fmt.Errorf("error deducting reserve balance: %w", err)
	}

	newTxUUID := uuid.New()
	newTx := models.Transaction{
		UUID:          newTxUUID,
		Description:   trimmedDesc,
		AmountCents:   amountCents,
		Date:          date,
		Category:      resolvedCategory,
		IsPaid:        true,
		ReserveSource: reserveUUID,
		Active:        true,
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (
			uuid, description, amount_cents, date, category, subcategory,
			payment_method, installments, tags, is_paid, reconciled, reserve_source, active
		) VALUES (?, ?, ?, ?, ?, '', '', '', '', 1, 0, ?, 1);
	`, newTx.UUID, newTx.Description, newTx.AmountCents, newTx.Date, newTx.Category, newTx.ReserveSource); err != nil {
		return models.Transaction{}, fmt.Errorf("error recording reserve withdrawal transaction: %w", err)
	}

	month := monthFromDate(date)
	if _, err := insertReserveMovementTx(tx, models.ReserveMovement{
		ReserveUUID:       reserveUUID,
		ReserveName:       reserveName,
		Type:              "withdrawal",
		AmountCents:       -amountCents,
		BalanceAfterCents: newBalance,
		Date:              date,
		Month:             month,
		TransactionUUID:   newTxUUID.String(),
		Note:              trimmedNote,
		CreatedAt:         now.UTC().Format(time.RFC3339),
	}); err != nil {
		return models.Transaction{}, err
	}

	if _, err := reconcileClosedMonthTx(tx, month, fmt.Sprintf("Withdrawal from %s", reserveName), now); err != nil {
		return models.Transaction{}, err
	}

	if err := tx.Commit(); err != nil {
		return models.Transaction{}, fmt.Errorf("error committing reserve withdrawal: %w", err)
	}
	return newTx, nil
}

// ReconcileClosedMonths sweeps positive unspent cash from any completed months since auto-sweep started.
func (r *Repository) ReconcileClosedMonths(now time.Time) ([]models.ReserveMonthReconciliation, error) {
	enabled, fromMonth, err := r.getReserveAutoSweepSettings()
	if err != nil || !enabled {
		return nil, err
	}

	currentMonth := now.Format("2006-01")
	if fromMonth >= currentMonth {
		return nil, nil
	}

	startMonthTime, err := time.Parse("2006-01", fromMonth)
	if err != nil {
		return nil, nil
	}
	currentMonthTime, err := time.Parse("2006-01", currentMonth)
	if err != nil {
		return nil, nil
	}

	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("error starting month-close reconciliation: %w", err)
	}
	defer tx.Rollback()

	defaultReserveUUID, defaultReserveName, currentBalance, err := resolveReserveTx(tx, "")
	if err != nil {
		return nil, err
	}

	var results []models.ReserveMonthReconciliation
	for cursor := startMonthTime; cursor.Before(currentMonthTime); cursor = cursor.AddDate(0, 1, 0) {
		monthKey := cursor.Format("2006-01")
		var alreadyClosed int
		if err := tx.QueryRow("SELECT COUNT(*) FROM reserve_closed_months WHERE month = ?;", monthKey).Scan(&alreadyClosed); err != nil {
			return nil, fmt.Errorf("error checking closed month %s: %w", monthKey, err)
		}
		if alreadyClosed > 0 {
			continue
		}

		freeCash, err := calculateMonthFreeCashBeforeCloseTx(tx, monthKey)
		if err != nil {
			return nil, err
		}
		sweepCents := freeCash
		if sweepCents < 0 {
			sweepCents = 0
		}

		nowUTC := now.UTC().Format(time.RFC3339)
		if _, err := tx.Exec(
			"INSERT INTO reserve_closed_months (month, reserve_uuid, swept_cents, closed_at) VALUES (?, ?, ?, ?);",
			monthKey, defaultReserveUUID, sweepCents, nowUTC,
		); err != nil {
			return nil, fmt.Errorf("error recording closed month %s: %w", monthKey, err)
		}

		if sweepCents > 0 {
			currentBalance += sweepCents
			if _, err := tx.Exec("UPDATE reserves SET balance_cents = ? WHERE uuid = ?;", currentBalance, defaultReserveUUID); err != nil {
				return nil, fmt.Errorf("error updating reserve for closed month %s: %w", monthKey, err)
			}
			lastDay := cursor.AddDate(0, 1, -1).Format("2006-01-02")
			if _, err := insertReserveMovementTx(tx, models.ReserveMovement{
				ReserveUUID:       defaultReserveUUID,
				ReserveName:       defaultReserveName,
				Type:              "month_close",
				AmountCents:       sweepCents,
				BalanceAfterCents: currentBalance,
				Date:              lastDay,
				Month:             monthKey,
				Note:              fmt.Sprintf("Automatic month close (%s)", monthKey),
				CreatedAt:         nowUTC,
			}); err != nil {
				return nil, err
			}
			results = append(results, models.ReserveMonthReconciliation{
				Month:       monthKey,
				ReserveUUID: defaultReserveUUID,
				ReserveName: defaultReserveName,
				DeltaCents:  sweepCents,
			})
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("error committing month-close reconciliation: %w", err)
	}
	return results, nil
}

// ReconcileClosedMonth adjusts a previously closed month's swept amount after a retroactive transaction change.
func (r *Repository) ReconcileClosedMonth(month string, reason string, now time.Time) (*models.ReserveMonthReconciliation, error) {
	if !isValidMonthString(month) {
		return nil, nil
	}
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("error starting closed-month adjustment: %w", err)
	}
	defer tx.Rollback()

	adj, err := reconcileClosedMonthTx(tx, month, reason, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("error committing closed-month adjustment: %w", err)
	}
	return adj, nil
}

func reconcileClosedMonthTx(tx *sql.Tx, month string, reason string, now time.Time) (*models.ReserveMonthReconciliation, error) {
	if !isValidMonthString(month) {
		return nil, nil
	}

	var reserveUUID string
	var oldSweptCents int64
	err := tx.QueryRow(
		"SELECT reserve_uuid, swept_cents FROM reserve_closed_months WHERE month = ?;",
		month,
	).Scan(&reserveUUID, &oldSweptCents)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error inspecting closed month %s: %w", month, err)
	}

	freeCash, err := calculateMonthFreeCashBeforeCloseTx(tx, month)
	if err != nil {
		return nil, err
	}
	newTargetSweep := freeCash
	if newTargetSweep < 0 {
		newTargetSweep = 0
	}

	delta := newTargetSweep - oldSweptCents
	if delta == 0 {
		return nil, nil
	}

	var reserveName string
	var currentBalance int64
	err = tx.QueryRow("SELECT name, balance_cents FROM reserves WHERE uuid = ?;", reserveUUID).Scan(&reserveName, &currentBalance)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error loading reserve for closed month %s: %w", month, err)
	}

	// Never push the reserve balance below zero if the user already withdrew funds.
	if currentBalance+delta < 0 {
		delta = -currentBalance
	}
	if delta == 0 {
		return nil, nil
	}

	newBalance := currentBalance + delta
	newRecordedSweep := oldSweptCents + delta
	if _, err := tx.Exec("UPDATE reserves SET balance_cents = ? WHERE uuid = ?;", newBalance, reserveUUID); err != nil {
		return nil, fmt.Errorf("error updating reserve for closed-month adjustment: %w", err)
	}
	if _, err := tx.Exec("UPDATE reserve_closed_months SET swept_cents = ? WHERE month = ?;", newRecordedSweep, month); err != nil {
		return nil, fmt.Errorf("error updating closed-month swept total: %w", err)
	}

	monthTime, _ := time.Parse("2006-01", month)
	lastDay := monthTime.AddDate(0, 1, -1).Format("2006-01-02")
	note := strings.TrimSpace(reason)
	if note == "" {
		note = fmt.Sprintf("Retroactive month-close adjustment (%s)", month)
	} else {
		note = fmt.Sprintf("Retroactive adjustment (%s): %s", month, note)
	}

	if _, err := insertReserveMovementTx(tx, models.ReserveMovement{
		ReserveUUID:       reserveUUID,
		ReserveName:       reserveName,
		Type:              "month_close_adjustment",
		AmountCents:       delta,
		BalanceAfterCents: newBalance,
		Date:              lastDay,
		Month:             month,
		Note:              note,
		CreatedAt:         now.UTC().Format(time.RFC3339),
	}); err != nil {
		return nil, err
	}

	return &models.ReserveMonthReconciliation{
		Month:       month,
		ReserveUUID: reserveUUID,
		ReserveName: reserveName,
		DeltaCents:  delta,
	}, nil
}

func calculateMonthFreeCashBeforeCloseTx(tx *sql.Tx, month string) (int64, error) {
	monthStart := month + "-01"
	parsed, err := time.Parse("2006-01", month)
	if err != nil {
		return 0, fmt.Errorf("invalid month %q: %w", month, err)
	}
	monthEnd := parsed.AddDate(0, 1, -1).Format("2006-01-02")

	var paidIncome, paidExpenses int64
	if err := tx.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN c.type = 1 THEN t.amount_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN c.type = -1 THEN t.amount_cents ELSE 0 END), 0)
		FROM transactions t
		INNER JOIN categories c ON c.name = t.category
		WHERE t.active = 1
		  AND t.is_paid = 1
		  AND c.active = 1
		  AND t.date BETWEEN ? AND ?;
	`, monthStart, monthEnd).Scan(&paidIncome, &paidExpenses); err != nil {
		return 0, fmt.Errorf("error calculating paid cash flow for %s: %w", month, err)
	}

	var manualTransfers int64
	if err := tx.QueryRow(`
		SELECT COALESCE(SUM(amount_cents), 0)
		FROM reserve_movements
		WHERE type = 'income_transfer'
		  AND month = ?;
	`, month).Scan(&manualTransfers); err != nil {
		return 0, fmt.Errorf("error calculating manual transfers for %s: %w", month, err)
	}

	return paidIncome - paidExpenses - manualTransfers, nil
}

func resolveReserveTx(tx *sql.Tx, reserveUUID string) (string, string, int64, error) {
	reserveUUID = strings.TrimSpace(reserveUUID)
	var query string
	var args []any
	if reserveUUID == "" {
		query = "SELECT uuid, name, balance_cents FROM reserves WHERE active = 1 ORDER BY is_default DESC, created_at ASC LIMIT 1;"
	} else {
		query = "SELECT uuid, name, balance_cents FROM reserves WHERE uuid = ? AND active = 1;"
		args = []any{reserveUUID}
	}

	var id, name string
	var balance int64
	err := tx.QueryRow(query, args...).Scan(&id, &name, &balance)
	if err == sql.ErrNoRows {
		return "", "", 0, fmt.Errorf("selected reserve was not found")
	}
	if err != nil {
		return "", "", 0, fmt.Errorf("error loading reserve: %w", err)
	}
	return id, name, balance, nil
}

func resolveIncomeCategoryTx(tx *sql.Tx, categoryName string) (string, error) {
	categoryName = strings.TrimSpace(categoryName)
	if categoryName != "" {
		var count int
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM categories WHERE name = ? AND type = 1 AND active = 1;",
			categoryName,
		).Scan(&count); err != nil {
			return "", fmt.Errorf("error validating income category: %w", err)
		}
		if count != 1 {
			return "", fmt.Errorf("choose an active income category for reserve withdrawals")
		}
		return categoryName, nil
	}

	var fallback string
	err := tx.QueryRow(
		"SELECT name FROM categories WHERE type = 1 AND active = 1 ORDER BY sort_order ASC, rowid ASC LIMIT 1;",
	).Scan(&fallback)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("create an active income column before withdrawing from a reserve")
	}
	if err != nil {
		return "", fmt.Errorf("error finding income category: %w", err)
	}
	return fallback, nil
}

func insertReserveMovementTx(tx *sql.Tx, movement models.ReserveMovement) (models.ReserveMovement, error) {
	if movement.UUID == "" {
		movement.UUID = uuid.New().String()
	}
	if _, err := tx.Exec(`
		INSERT INTO reserve_movements (
			uuid, reserve_uuid, type, amount_cents, balance_after_cents,
			date, month, transaction_uuid, note, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`, movement.UUID, movement.ReserveUUID, movement.Type, movement.AmountCents,
		movement.BalanceAfterCents, movement.Date, movement.Month,
		movement.TransactionUUID, movement.Note, movement.CreatedAt); err != nil {
		return models.ReserveMovement{}, fmt.Errorf("error recording reserve movement: %w", err)
	}
	return movement, nil
}

func monthFromDate(date string) string {
	if len(date) >= 7 {
		return date[:7]
	}
	return ""
}

// adjustReserveForWithdrawalMutationTx keeps reserve balances synchronized when a reserve-withdrawal
// transaction in Incomes is archived, restored, or edited.
func adjustReserveForWithdrawalMutationTx(tx *sql.Tx, reserveUUID string, deltaReserveCents int64, txDate, txUUID, note string, now time.Time) error {
	if reserveUUID == "" || deltaReserveCents == 0 {
		return nil
	}
	var reserveName string
	var currentBalance int64
	err := tx.QueryRow("SELECT name, balance_cents FROM reserves WHERE uuid = ?;", reserveUUID).Scan(&reserveName, &currentBalance)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("error loading linked reserve: %w", err)
	}
	newBalance := currentBalance + deltaReserveCents
	if newBalance < 0 {
		return fmt.Errorf("insufficient balance in %q to complete this change", reserveName)
	}
	if _, err := tx.Exec("UPDATE reserves SET balance_cents = ? WHERE uuid = ?;", newBalance, reserveUUID); err != nil {
		return fmt.Errorf("error updating linked reserve balance: %w", err)
	}

	movementType := "withdrawal_reversal"
	if deltaReserveCents < 0 {
		movementType = "withdrawal"
	}
	_, err = insertReserveMovementTx(tx, models.ReserveMovement{
		ReserveUUID:       reserveUUID,
		ReserveName:       reserveName,
		Type:              movementType,
		AmountCents:       deltaReserveCents,
		BalanceAfterCents: newBalance,
		Date:              txDate,
		Month:             monthFromDate(txDate),
		TransactionUUID:   txUUID,
		Note:              note,
		CreatedAt:         now.UTC().Format(time.RFC3339),
	})
	return err
}
