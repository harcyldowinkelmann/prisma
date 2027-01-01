package models

import "github.com/google/uuid"

// MaxSafeAmountCents is the largest cent value that JavaScript can represent exactly.
const MaxSafeAmountCents int64 = 9007199254740991

// Transaction represents an income or expense stored by Prisma.
type Transaction struct {
	UUID          uuid.UUID `json:"id"`
	Description   string    `json:"description"`
	AmountCents   int64     `json:"amount_cents"`
	Date          string    `json:"date"`
	Category      string    `json:"category"`
	Subcategory   string    `json:"subcategory"`
	PaymentMethod string    `json:"payment_method"`
	Installments  string    `json:"installments"`
	Tags          string    `json:"tags"`
	IsPaid        bool      `json:"is_paid"`
	Reconciled    bool      `json:"reconciled"`
	ReserveSource string    `json:"reserve_source"`
	Active        bool      `json:"active"`
}

// TransactionFilters contains the optional criteria for transaction searches.
type TransactionFilters struct {
	Search          *string `json:"search"`
	Description     *string `json:"description"`
	AmountCents     *int64  `json:"amount_cents"`
	MinAmountCents  *int64  `json:"min_amount_cents"`
	MaxAmountCents  *int64  `json:"max_amount_cents"`
	Date            *string `json:"date"`
	StartDate       *string `json:"start_date"`
	EndDate         *string `json:"end_date"`
	Category        *string `json:"category"`
	Subcategory     *string `json:"subcategory"`
	PaymentMethod   *string `json:"payment_method"`
	Tag             *string `json:"tag"`
	IsPaid          *bool   `json:"is_paid"`
	Reconciled      *bool   `json:"reconciled"`
	IncludeArchived bool    `json:"include_archived"`
	OnlyArchived    bool    `json:"only_archived"`
	Page            int     `json:"page"`
	PageSize        int     `json:"page_size"`
}

// TransactionPage contains one page of matching transactions and the total count.
type TransactionPage struct {
	Items      []Transaction `json:"items"`
	TotalCount int           `json:"total_count"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
}

// SettingItem is a generic model for settings like subcategories, payment methods, and tags.
type SettingItem struct {
	UUID   string `json:"uuid"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}
