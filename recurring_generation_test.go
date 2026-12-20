package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestWatchRecurringMonthsUsesTheLocalMonthAndRetriesFailures(t *testing.T) {
	local := time.FixedZone("local", -3*60*60)
	checksAt := []time.Time{
		time.Date(2027, time.December, 31, 23, 59, 0, 0, local), // Already in January UTC.
		time.Date(2028, time.January, 1, 0, 0, 0, 0, local),
		time.Date(2028, time.January, 1, 0, 1, 0, 0, local),
		time.Date(2028, time.January, 1, 0, 2, 0, 0, local),
		time.Date(2028, time.February, 10, 12, 0, 0, 0, local),
		time.Date(2028, time.February, 10, 12, 1, 0, 0, local),
		time.Date(2028, time.April, 10, 12, 0, 0, 0, local), // Resume after skipping a month.
		time.Date(2028, time.March, 10, 12, 0, 0, 0, local), // Clock moved back.
	}
	checks := make(chan time.Time, len(checksAt))
	for range checksAt {
		checks <- checksAt[0] // The tick value might be stale after sleep.
	}
	close(checks)

	var dates []string
	notifications := 0
	watchRecurringMonths(context.Background(), checks, "2027-12-31", func() time.Time {
		now := checksAt[0]
		checksAt = checksAt[1:]
		return now
	}, func(throughDate string) (int, error) {
		dates = append(dates, throughDate)
		switch len(dates) {
		case 1:
			return 0, errors.New("database busy")
		case 3:
			return 0, nil // A successful month with nothing missing still advances the checkpoint.
		default:
			return 2, nil
		}
	}, func() { notifications++ })

	want := []string{"2028-01-31", "2028-01-31", "2028-02-29", "2028-04-30"}
	if !slices.Equal(dates, want) || notifications != 2 {
		t.Fatalf("expected dates %v and two refreshes, got %v and %d refreshes", want, dates, notifications)
	}
}

func TestWatchRecurringMonthsStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	checks := make(chan time.Time, 2)
	checks <- time.Now()
	checks <- time.Now()
	calls := 0
	watchRecurringMonths(ctx, checks, "", time.Now, func(string) (int, error) {
		calls++
		cancel()
		return 1, nil
	}, func() { t.Fatal("refresh was sent during shutdown") })
	if calls != 1 {
		t.Fatalf("expected only the generation already in progress to finish, got %d", calls)
	}
}
