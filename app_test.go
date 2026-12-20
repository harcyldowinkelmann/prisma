package main

import (
	"context"
	"errors"
	"prisma/internal/database"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func TestDatabaseStartupFailureShowsOneDialogBeforeQuitting(t *testing.T) {
	app := NewApp()
	databaseErr := errors.New("unable to open database file")
	databaseOpening := make(chan struct{})
	finishOpening := make(chan struct{})
	go app.startup(context.Background(), func() (*database.Repository, error) {
		close(databaseOpening)
		<-finishOpening
		return nil, databaseErr
	})
	<-databaseOpening
	select {
	case <-app.startupDone:
		close(finishOpening)
		t.Fatal("startup reported completion before opening the database")
	default:
		close(finishOpening)
	}
	if app.WaitForStartup() || !errors.Is(app.startupErr, databaseErr) || app.db != nil || app.notifierDone != nil || app.recurringGenerationDone != nil {
		t.Fatal("expected the database failure to prevent normal startup")
	}

	dialogContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	dialogs, quits := 0, 0
	showDialog := func(ctx context.Context, options runtime.MessageDialogOptions) (string, error) {
		if ctx != dialogContext || options.Type != runtime.ErrorDialog || options.Title == "" ||
			!strings.Contains(options.Message, "SQLite") || !strings.Contains(options.Message, databaseErr.Error()) {
			t.Fatalf("unexpected startup dialog: %#v", options)
		}
		if quits != 0 {
			t.Fatal("quit was called before the dialog was dismissed")
		}
		dialogs++
		return "OK", nil
	}
	quit := func(ctx context.Context) {
		if ctx != dialogContext || dialogs != 1 {
			t.Fatal("expected quit to use the dialog context after showing one dialog")
		}
		quits++
	}
	app.reportStartupFailure(dialogContext, showDialog, quit)
	app.reportStartupFailure(dialogContext, showDialog, quit)
	if dialogs != 1 || quits != 1 {
		t.Fatalf("expected exactly one dialog and one quit, got %d dialogs and %d quits", dialogs, quits)
	}
}

func TestDatabaseStartupFailureStillQuitsIfTheDialogFails(t *testing.T) {
	app := NewApp()
	app.startup(context.Background(), func() (*database.Repository, error) {
		return nil, errors.New("cannot initialize database tables")
	})
	quit := false
	app.reportStartupFailure(context.Background(), func(context.Context, runtime.MessageDialogOptions) (string, error) {
		return "", errors.New("dialog unavailable")
	}, func(context.Context) { quit = true })
	if !quit {
		t.Fatal("expected the application to request shutdown when the dialog fails")
	}
}

func TestReadyApplicationDoesNotShowStartupError(t *testing.T) {
	app := NewApp()
	close(app.startupDone)
	if !app.WaitForStartup() {
		t.Fatal("expected the frontend to start after a successful initialization")
	}
	app.reportStartupFailure(context.Background(), func(context.Context, runtime.MessageDialogOptions) (string, error) {
		t.Fatal("showed an error after a successful initialization")
		return "", nil
	}, func(context.Context) { t.Fatal("quit after a successful initialization") })
}

func TestParseAmountToCents(t *testing.T) {
	testCases := []struct {
		name  string
		input string
		cents int64
	}{
		{name: "whole units", input: "125", cents: 12500},
		{name: "one decimal place", input: "125.4", cents: 12540},
		{name: "two decimal places", input: "125.45", cents: 12545},
		{name: "leading decimal point", input: ".05", cents: 5},
		{name: "leading zeros", input: "0001.20", cents: 120},
		{name: "surrounding spaces", input: " 0.01 ", cents: 1},
		{name: "largest supported value", input: "90071992547409.91", cents: 9007199254740991},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			cents, err := parseAmountToCents(testCase.input)
			if err != nil {
				t.Fatalf("parse amount: %v", err)
			}
			if cents != testCase.cents {
				t.Fatalf("expected %d cents, got %d", testCase.cents, cents)
			}
		})
	}
}

func TestParseAmountToCentsRejectsInvalidValues(t *testing.T) {
	invalidValues := []string{
		"",
		"0",
		"0.00",
		"-1.00",
		"1.001",
		"1,00",
		"one",
		"1.2.3",
		"90071992547409.92",
	}

	for _, value := range invalidValues {
		t.Run(value, func(t *testing.T) {
			if _, err := parseAmountToCents(value); err == nil {
				t.Fatal("expected invalid amount to be rejected")
			}
		})
	}
}

func TestEnsureFileExtension(t *testing.T) {
	testCases := []struct {
		name      string
		path      string
		extension string
		want      string
	}{
		{name: "adds missing extension", path: `C:\Exports\prisma-backup`, extension: ".json", want: `C:\Exports\prisma-backup.json`},
		{name: "keeps matching extension", path: `C:\Exports\prisma-backup.json`, extension: ".json", want: `C:\Exports\prisma-backup.json`},
		{name: "matches extension case insensitively", path: `C:\Exports\transactions.CSV`, extension: ".csv", want: `C:\Exports\transactions.CSV`},
		{name: "appends requested extension after another one", path: `C:\Exports\backup.txt`, extension: ".json", want: `C:\Exports\backup.txt.json`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := ensureFileExtension(testCase.path, testCase.extension); got != testCase.want {
				t.Fatalf("expected %q, got %q", testCase.want, got)
			}
		})
	}
}
