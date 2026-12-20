package statement

import (
	"prisma/internal/models"
	"slices"
	"testing"
)

func TestInspectDetectsSemicolonColumnsAndEuropeanDate(t *testing.T) {
	content := "Date;Description;Debit;Credit\n27/08/2026;Coffee;12,34;\n"
	inspection, err := Inspect(content, "auto", true)
	if err != nil {
		t.Fatalf("inspect statement: %v", err)
	}
	if inspection.Delimiter != "semicolon" {
		t.Fatalf("expected semicolon delimiter, got %q", inspection.Delimiter)
	}
	if inspection.DetectedDateColumn != 0 || inspection.DetectedDescriptionColumn != 1 ||
		inspection.DetectedDebitColumn != 2 || inspection.DetectedCreditColumn != 3 {
		t.Fatalf("unexpected detected columns: %#v", inspection)
	}
	if inspection.DetectedDateFormat != "dd/mm/yyyy" {
		t.Fatalf("expected DD/MM/YYYY detection, got %q", inspection.DetectedDateFormat)
	}
}

func TestPortugueseStatementHeadersMapToUsableColumns(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		delimiter   string
		columns     [5]int // Date, description, amount, debit, credit.
		dateFormat  string
		date        string
		description string
		amounts     []int64
		types       []int
	}{
		{
			name: "signed amounts and decomposed accents",
			content: "\ufeffIdentificador;Valor (R$);DESCRIC\u0327A\u0303O;DATA DA TRANSAÇÃO;Saldo\n" +
				"abc;-123,45;Mercado;08/09/2026;2.000,00\n",
			delimiter: "semicolon", columns: [5]int{3, 2, 1, -1, -1},
			dateFormat: "dd/mm/yyyy", date: "2026-09-08", description: "Mercado",
			amounts: []int64{12345}, types: []int{-1},
		},
		{
			name: "separate debit and credit with currency labels",
			content: "Data do lançamento;Histórico;Saldo (R$);Crédito (BRL);Débito (R$)\n" +
				"27/08/2026;Mercado;500,00;;25,40\n28/08/2026;Reembolso;512,35;12,35;\n",
			delimiter: "semicolon", columns: [5]int{0, 1, -1, 4, 3},
			dateFormat: "dd/mm/yyyy", date: "2026-08-27", description: "Mercado",
			amounts: []int64{2540, 1235}, types: []int{-1, 1},
		},
		{
			name: "unaccented inputs and outputs",
			content: "Data Mov.\tLancamento\tSaidas\tEntradas\n" +
				"2026-08-27\tInternet\t80,00\t\n2026-08-28\tReembolso\t\t12,35\n",
			delimiter: "tab", columns: [5]int{0, 1, -1, 2, 3},
			dateFormat: "yyyy-mm-dd", date: "2026-08-27", description: "Internet",
			amounts: []int64{8000, 1235}, types: []int{-1, 1},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inspection, err := Inspect(test.content, "auto", true)
			if err != nil {
				t.Fatalf("inspect statement: %v", err)
			}
			columns := [5]int{
				inspection.DetectedDateColumn, inspection.DetectedDescriptionColumn, inspection.DetectedAmountColumn,
				inspection.DetectedDebitColumn, inspection.DetectedCreditColumn,
			}
			if columns != test.columns || inspection.Delimiter != test.delimiter || inspection.DetectedDateFormat != test.dateFormat {
				t.Fatalf("unexpected inspection: %#v", inspection)
			}

			mode := "signed"
			if inspection.DetectedAmountColumn == -1 {
				mode = "debit_credit"
			}
			preview, err := Parse(test.content, models.StatementParseOptions{
				Delimiter: inspection.Delimiter, HasHeader: true,
				DateColumn: inspection.DetectedDateColumn, DescriptionColumn: inspection.DetectedDescriptionColumn,
				AmountMode: mode, AmountColumn: inspection.DetectedAmountColumn,
				DebitColumn: inspection.DetectedDebitColumn, CreditColumn: inspection.DetectedCreditColumn,
				DateFormat: inspection.DetectedDateFormat, DecimalSeparator: "auto",
			})
			if err != nil || len(preview.Rows) != len(test.amounts) || len(preview.Errors) != 0 {
				t.Fatalf("unexpected preview from detected columns: %#v, %v", preview, err)
			}
			if preview.Rows[0].Date != test.date || preview.Rows[0].Description != test.description {
				t.Fatalf("unexpected date or description: %#v", preview.Rows[0])
			}
			for index, row := range preview.Rows {
				if row.AmountCents != test.amounts[index] || row.Type != test.types[index] {
					t.Fatalf("unexpected amount or direction: %#v", row)
				}
			}
		})
	}
}

func TestInspectPreservesOriginalHeadersAndDoesNotUseBalanceAsAmount(t *testing.T) {
	content := "Data;Descrição;Saldo (R$);Valor do saldo;Documento\n08/27/2026;Transferência;500,00;100,00;1\n"
	inspection, err := Inspect(content, "auto", true)
	if err != nil {
		t.Fatalf("inspect statement: %v", err)
	}
	headers := []string{"Data", "Descrição", "Saldo (R$)", "Valor do saldo", "Documento"}
	if !slices.Equal(inspection.Headers, headers) || inspection.DetectedDateColumn != 0 || inspection.DetectedDescriptionColumn != 1 {
		t.Fatalf("expected verbatim headers and detected date and description: %#v", inspection)
	}
	if inspection.DetectedAmountColumn != -1 || inspection.DetectedDebitColumn != -1 || inspection.DetectedCreditColumn != -1 {
		t.Fatalf("a balance or document column was mistaken for a transaction amount: %#v", inspection)
	}
	if inspection.DetectedDateFormat != "mm/dd/yyyy" {
		t.Fatalf("unambiguous date did not take precedence over the Portuguese header: %#v", inspection)
	}
}

func TestParseSignedAmountsUsesExactCentsAndStableOccurrences(t *testing.T) {
	content := "Date;Description;Amount\n27/08/2026;Coffee;-12,34\n27/08/2026;Coffee;-12,34\n28/08/2026;Salary;1.234,56\n"
	options := models.StatementParseOptions{
		Delimiter: "semicolon", HasHeader: true, DateColumn: 0, DescriptionColumn: 1,
		AmountMode: "signed", AmountColumn: 2, DateFormat: "dd/mm/yyyy", DecimalSeparator: "auto",
	}
	preview, err := Parse(content, options)
	if err != nil {
		t.Fatalf("parse statement: %v", err)
	}
	if len(preview.Rows) != 3 || len(preview.Errors) != 0 {
		t.Fatalf("unexpected statement preview: %#v", preview)
	}
	if preview.Rows[0].Date != "2026-08-27" || preview.Rows[0].AmountCents != 1234 || preview.Rows[0].Type != -1 {
		t.Fatalf("unexpected expense row: %#v", preview.Rows[0])
	}
	if preview.Rows[2].AmountCents != 123456 || preview.Rows[2].Type != 1 {
		t.Fatalf("unexpected income row: %#v", preview.Rows[2])
	}
	if preview.Rows[0].Fingerprint == preview.Rows[1].Fingerprint || preview.Rows[1].Occurrence != 2 {
		t.Fatal("expected repeated legitimate rows to receive distinct occurrence fingerprints")
	}

	repeatedPreview, err := Parse(content, options)
	if err != nil {
		t.Fatalf("repeat statement parse: %v", err)
	}
	for index := range preview.Rows {
		if preview.Rows[index].Fingerprint != repeatedPreview.Rows[index].Fingerprint {
			t.Fatalf("fingerprint changed at row %d", index+1)
		}
	}
}

func TestParseDebitAndCreditColumnsReportsInvalidRows(t *testing.T) {
	content := "Date,Description,Debit,Credit\n08/27/2026,Rent,100,\n08/28/2026,Refund,,25.50\ninvalid,Broken,1.00,2.00\n"
	options := models.StatementParseOptions{
		Delimiter: "comma", HasHeader: true, DateColumn: 0, DescriptionColumn: 1,
		AmountMode: "debit_credit", DebitColumn: 2, CreditColumn: 3,
		DateFormat: "mm/dd/yyyy", DecimalSeparator: "dot", AmountColumn: -1,
	}
	preview, err := Parse(content, options)
	if err != nil {
		t.Fatalf("parse debit and credit statement: %v", err)
	}
	if len(preview.Rows) != 2 || len(preview.Errors) != 1 {
		t.Fatalf("unexpected statement preview: %#v", preview)
	}
	if preview.Rows[0].Type != -1 || preview.Rows[0].AmountCents != 10000 {
		t.Fatalf("unexpected debit row: %#v", preview.Rows[0])
	}
	if preview.Rows[1].Type != 1 || preview.Rows[1].AmountCents != 2550 {
		t.Fatalf("unexpected credit row: %#v", preview.Rows[1])
	}
	if preview.Errors[0].RowNumber != 4 {
		t.Fatalf("expected error on CSV row 4, got %#v", preview.Errors[0])
	}
}

func TestParseWholeAmountsWithExplicitDecimalSeparator(t *testing.T) {
	tests := []struct {
		separator string
		grouped   string
		invalid   string
	}{
		{separator: "dot", grouped: "1,234", invalid: "1,23"},
		{separator: "comma", grouped: "1.234", invalid: "1.23"},
	}
	for _, test := range tests {
		t.Run(test.separator, func(t *testing.T) {
			content := "Date;Description;Amount\n2026-08-27;Income;10\n2026-08-27;Expense;-20\n" +
				"2026-08-27;Grouped;" + test.grouped + "\n2026-08-27;Invalid;" + test.invalid + "\n"
			preview, err := Parse(content, models.StatementParseOptions{
				Delimiter: "semicolon", HasHeader: true, DateColumn: 0, DescriptionColumn: 1,
				AmountMode: "signed", AmountColumn: 2, DateFormat: "yyyy-mm-dd", DecimalSeparator: test.separator,
			})
			if err != nil {
				t.Fatalf("parse whole amounts: %v", err)
			}
			if len(preview.Rows) != 3 || len(preview.Errors) != 1 || preview.Errors[0].RowNumber != 5 {
				t.Fatalf("unexpected statement preview: %#v", preview)
			}
			if preview.Rows[0].AmountCents != 1000 || preview.Rows[0].Type != 1 ||
				preview.Rows[1].AmountCents != 2000 || preview.Rows[1].Type != -1 ||
				preview.Rows[2].AmountCents != 123400 {
				t.Fatalf("unexpected parsed whole amounts: %#v", preview.Rows)
			}
		})
	}
}
