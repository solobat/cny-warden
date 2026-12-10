package domain

import "time"

type TradingDay struct {
	Date         string `json:"date"`
	Open         bool   `json:"open"`
	PreviousDate string `json:"previousDate"`
}

// PremarketRun is durable delivery state, separate from expiring research caches.
type PremarketRun struct {
	Date      string     `json:"date"`
	Status    string     `json:"status"`
	Attempts  int        `json:"attempts"`
	Title     string     `json:"title,omitempty"`
	Body      string     `json:"body,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt"`
	SentAt    *time.Time `json:"sentAt,omitempty"`
	LastError string     `json:"lastError,omitempty"`
}
