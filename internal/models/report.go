package models

// ReportGroup summarizes expense transactions that share one report dimension.
type ReportGroup struct {
	Name                 string  `json:"name"`
	TotalAmountCents     int64   `json:"total_amount_cents"`
	PaidAmountCents      int64   `json:"paid_amount_cents"`
	PendingAmountCents   int64   `json:"pending_amount_cents"`
	TransactionCount     int     `json:"transaction_count"`
	PercentageOfExpenses float64 `json:"percentage_of_expenses"`
}

// SpendingReport summarizes active transactions of one type (expenses or income)
// for an inclusive date range.
type SpendingReport struct {
	StartDate            string        `json:"start_date"`
	EndDate              string        `json:"end_date"`
	TotalExpensesCents   int64         `json:"total_expenses_cents"`
	PaidExpensesCents    int64         `json:"paid_expenses_cents"`
	PendingExpensesCents int64         `json:"pending_expenses_cents"`
	TransactionCount     int           `json:"transaction_count"`
	ByCategory           []ReportGroup `json:"by_category"`
	BySubcategory        []ReportGroup `json:"by_subcategory"`
	ByPaymentMethod      []ReportGroup `json:"by_payment_method"`
	ByTag                []ReportGroup `json:"by_tag"`
}

// MonthlyCashFlow summarizes active income, expenses, and balances for one calendar month.
type MonthlyCashFlow struct {
	Month                string `json:"month"`
	TotalIncomeCents     int64  `json:"total_income_cents"`
	ReceivedIncomeCents  int64  `json:"received_income_cents"`
	PendingIncomeCents   int64  `json:"pending_income_cents"`
	TotalExpensesCents   int64  `json:"total_expenses_cents"`
	PaidExpensesCents    int64  `json:"paid_expenses_cents"`
	PendingExpensesCents int64  `json:"pending_expenses_cents"`
	ActualBalanceCents   int64  `json:"actual_balance_cents"`
	ExpectedBalanceCents int64  `json:"expected_balance_cents"`
}

// CashFlowReport compares active income and expenses across an inclusive date range and by month.
type CashFlowReport struct {
	StartDate            string            `json:"start_date"`
	EndDate              string            `json:"end_date"`
	TotalIncomeCents     int64             `json:"total_income_cents"`
	ReceivedIncomeCents  int64             `json:"received_income_cents"`
	PendingIncomeCents   int64             `json:"pending_income_cents"`
	TotalExpensesCents   int64             `json:"total_expenses_cents"`
	PaidExpensesCents    int64             `json:"paid_expenses_cents"`
	PendingExpensesCents int64             `json:"pending_expenses_cents"`
	ActualBalanceCents   int64             `json:"actual_balance_cents"`
	ExpectedBalanceCents int64             `json:"expected_balance_cents"`
	SavingsRate          float64           `json:"savings_rate"`
	HasIncome            bool              `json:"has_income"`
	Months               []MonthlyCashFlow `json:"months"`
}
