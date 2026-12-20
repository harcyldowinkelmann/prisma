package main

import (
	"context"
	"log"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const recurringGenerationInterval = time.Minute

func lastDayOfMonth(date time.Time) string {
	return time.Date(date.Year(), date.Month()+1, 0, 0, 0, 0, 0, date.Location()).Format("2006-01-02")
}

func (a *App) startRecurringGeneration(ctx context.Context, lastGeneratedThrough string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(recurringGenerationInterval)
		defer ticker.Stop()
		watchRecurringMonths(ctx, ticker.C, lastGeneratedThrough, time.Now, a.GenerateRecurringTransactions, func() {
			runtime.EventsEmit(ctx, "recurring-transactions-generated")
		})
	}()
	return done
}

func watchRecurringMonths(ctx context.Context, checks <-chan time.Time, lastGeneratedThrough string, now func() time.Time, generate func(string) (int, error), notify func()) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, open := <-checks:
			if !open || ctx.Err() != nil {
				return
			}
			// Read the current local time in case the computer slept after the tick was sent.
			throughDate := lastDayOfMonth(now())
			if throughDate <= lastGeneratedThrough {
				continue
			}
			count, err := generate(throughDate)
			if err != nil {
				log.Printf("Could not generate recurring transactions through %s: %v", throughDate, err)
				continue
			}
			lastGeneratedThrough = throughDate
			if count > 0 && ctx.Err() == nil {
				notify()
			}
		}
	}
}
