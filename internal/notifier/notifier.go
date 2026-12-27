package notifier

import (
	"context"
	"fmt"
	"log"
	"prisma/internal/database"
	"prisma/internal/models"
	"time"
)

const notificationCheckInterval = time.Hour

type notificationSender interface {
	Send(title string, message string) error
}

type notificationRepository interface {
	GetNotificationsEnabled() (bool, error)
	GetCurrencyCode() (string, error)
	GetPendingNotifications(todayDate string) ([]models.Transaction, error)
	MarkAsNotified(uuid string, date string) error
}

// IsSupported reports whether desktop notifications are supported on the current operating system.
func IsSupported() bool {
	return newNotificationSender() != nil
}

// StartBackgroundNotifier checks for unpaid expenses until the application context is canceled.
// The returned channel is closed after the background worker has stopped.
func StartBackgroundNotifier(ctx context.Context, repo *database.Repository) <-chan struct{} {
	sender := newNotificationSender()
	if sender == nil {
		log.Println("Desktop notifications are not supported on this operating system.")
		done := make(chan struct{})
		close(done)
		return done
	}

	return runBackgroundNotifier(ctx, repo, sender, notificationCheckInterval)
}

func runBackgroundNotifier(ctx context.Context, repo notificationRepository, sender notificationSender, interval time.Duration) <-chan struct{} {
	if interval <= 0 {
		interval = notificationCheckInterval
	}
	done := make(chan struct{})

	go func() {
		defer close(done)
		log.Println("Starting background notification service...")
		select {
		case <-ctx.Done():
			log.Println("Background notification service stopped.")
			return
		default:
		}

		checkAndNotify(repo, sender, time.Now().Format("2006-01-02"))

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				log.Println("Background notification service stopped.")
				return
			case <-ticker.C:
				checkAndNotify(repo, sender, time.Now().Format("2006-01-02"))
			}
		}
	}()

	return done
}

func checkAndNotify(repo notificationRepository, sender notificationSender, todayDate string) {
	enabled, err := repo.GetNotificationsEnabled()
	if err != nil {
		log.Printf("Failed to read notification settings: %v", err)
		return
	}
	if !enabled {
		return
	}

	pending, err := repo.GetPendingNotifications(todayDate)
	if err != nil {
		log.Printf("Failed to fetch pending expenses: %v", err)
		return
	}
	currencyCode, err := repo.GetCurrencyCode()
	if err != nil {
		log.Printf("Failed to read currency settings, using USD: %v", err)
		currencyCode = "USD"
	}

	for _, transaction := range pending {
		message := fmt.Sprintf(
			"You have an unpaid expense: %s for %s",
			transaction.Description,
			formatNotificationAmount(transaction.AmountCents, currencyCode),
		)
		if err := sender.Send("Payment Reminder", message); err != nil {
			log.Printf("Failed to send payment reminder: %v", err)
			continue
		}

		if err := repo.MarkAsNotified(transaction.UUID.String(), todayDate); err != nil {
			log.Printf("Failed to mark transaction as notified: %v", err)
		}
	}
}

func formatNotificationAmount(amountCents int64, currencyCode string) string {
	symbols := map[string]string{
		"AUD": "A$",
		"BRL": "R$",
		"CAD": "CA$",
		"EUR": "€",
		"GBP": "£",
		"JPY": "¥",
		"USD": "$",
	}
	symbol, ok := symbols[currencyCode]
	if !ok {
		symbol = currencyCode + " "
	}
	prefix := symbol
	if amountCents < 0 {
		prefix = "-" + symbol
		amountCents = -amountCents
	}

	if currencyCode == "JPY" {
		return fmt.Sprintf("%s%d", prefix, (amountCents+50)/100)
	}
	return fmt.Sprintf("%s%d.%02d", prefix, amountCents/100, amountCents%100)
}
