package main

import (
	"financialsteward/backend/internal/finance"
	"time"
)

func phuongDate(g finance.PhuongGroup, round int, loc *time.Location) (time.Time, error) {
	start, err := time.ParseInLocation("2006-01-02", g.StartDate, loc)
	if err != nil {
		return time.Time{}, err
	}
	days, months := g.IntervalDays, g.IntervalMonths
	if days == 0 && months == 0 {
		switch g.Cycle {
		case "daily":
			days = 1
		case "weekly":
			days = 7
		default:
			months = 1
		}
	}
	if days > 0 {
		return start.AddDate(0, 0, days*(round-1)), nil
	}
	sy, sm, sd := start.Date()
	first := time.Date(sy, sm+time.Month(months*(round-1)), 1, 12, 0, 0, 0, loc)
	y, m, _ := first.Date()
	last := time.Date(y, m+1, 0, 12, 0, 0, 0, loc).Day()
	return time.Date(y, m, min(sd, last), 12, 0, 0, 0, loc), nil
}

// Only confirmed payout events change future dues; planned payouts never do.
func phuongRoundAmount(g finance.PhuongGroup, entries []finance.PhuongEntry, round int) float64 {
	result := g.Contribution * float64(max(1, g.ShareCount))
	for _, e := range entries {
		if e.GroupID == g.ID && e.Kind == "payout" && e.Round < round && e.PostPayoutIncrement != nil {
			result += *e.PostPayoutIncrement
		}
	}
	return result
}

func phuongRoundRemaining(g finance.PhuongGroup, entries []finance.PhuongEntry, round int) float64 {
	result := phuongRoundAmount(g, entries, round)
	for _, e := range entries {
		if e.GroupID != g.ID || e.Round != round {
			continue
		}
		if e.Kind == "contribution" {
			result -= e.Amount
		}
		if e.Kind == "payout" {
			result -= e.WithheldContribution
		}
	}
	return max(0, result)
}

// Gross nominal commitment, including contributions covered at payout.
func monthlyPhuongCommitment(d finance.Data, now time.Time) float64 {
	month := now.Format("2006-01")
	amount := 0.0
	for _, g := range d.PhuongGroups {
		if g.Status != "active" {
			continue
		}
		for round := 1; round <= g.Rounds; round++ {
			day, err := phuongDate(g, round, now.Location())
			if err != nil {
				break
			}
			dateMonth := day.Format("2006-01")
			if dateMonth > month {
				break
			}
			if dateMonth == month {
				amount += phuongRoundAmount(g, d.PhuongEntries, round)
			}
		}
	}
	return amount
}
