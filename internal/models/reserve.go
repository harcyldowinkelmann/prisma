package models

// Reserve represents an Emergency Fund or savings bucket tracked locally by Prisma.
type Reserve struct {
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	BalanceCents int64  `json:"balance_cents"`
	TargetCents  int64  `json:"target_cents"`
	IsDefault    bool   `json:"is_default"`
	Active       bool   `json:"active"`
	CreatedAt    string `json:"created_at"`
}

// ReserveMovement records one auditable change to a reserve balance.
type ReserveMovement struct {
	UUID              string `json:"uuid"`
	ReserveUUID       string `json:"reserve_uuid"`
	ReserveName       string `json:"reserve_name"`
	Type              string `json:"type"`
	AmountCents       int64  `json:"amount_cents"`
	BalanceAfterCents int64  `json:"balance_after_cents"`
	Date              string `json:"date"`
	Month             string `json:"month"`
	TransactionUUID   string `json:"transaction_uuid"`
	Note              string `json:"note"`
	CreatedAt         string `json:"created_at"`
}

// ReserveClosedMonth tracks the net unspent balance swept to a reserve for a closed month.
type ReserveClosedMonth struct {
	Month       string `json:"month"`
	ReserveUUID string `json:"reserve_uuid"`
	SweptCents  int64  `json:"swept_cents"`
	ClosedAt    string `json:"closed_at"`
}

// ReserveOverview bundles reserves, recent history, runway estimate, and per-income transfers.
type ReserveOverview struct {
	Reserves                   []Reserve            `json:"reserves"`
	TotalBalanceCents          int64                `json:"total_balance_cents"`
	AverageMonthlyExpenseCents int64                `json:"average_monthly_expense_cents"`
	RunwayMonths               float64              `json:"runway_months"`
	AutoSweepEnabled           bool                 `json:"auto_sweep_enabled"`
	AutoSweepFromMonth         string               `json:"auto_sweep_from_month"`
	Movements                  []ReserveMovement    `json:"movements"`
	ClosedMonths               []ReserveClosedMonth `json:"closed_months"`
	IncomeTransfersByTx        map[string]int64     `json:"income_transfers_by_tx"`
}

// ReserveMonthReconciliation summarizes an automatic closed-month adjustment.
type ReserveMonthReconciliation struct {
	Month       string `json:"month"`
	ReserveUUID string `json:"reserve_uuid"`
	ReserveName string `json:"reserve_name"`
	DeltaCents  int64  `json:"delta_cents"`
}
