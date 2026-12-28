package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"slices"
	"time"
)

func phuongThrough(entries []finance.PhuongEntry, cutoff string) []finance.PhuongEntry {
	future := func(e finance.PhuongEntry) bool { return e.Date > cutoff }
	if !slices.ContainsFunc(entries, future) {
		return entries
	}
	return slices.DeleteFunc(slices.Clone(entries), future)
}

func phuongDate(g finance.PhuongGroup, round int, loc *time.Location) (time.Time, error) {
	start, err := time.ParseInLocation("2006-01-02", g.StartDate, loc)
	if err != nil {
		return time.Time{}, err
	}
	offset := round - max(1, g.AnchorRound)
	if len(g.MonthlyDays) > 0 {
		idx := -1
		for i, day := range g.MonthlyDays {
			if day == start.Day() {
				idx = i
				break
			}
		}
		if idx < 0 {
			return time.Time{}, fmt.Errorf("anchor not on monthly days")
		}
		pos := idx + offset
		count := len(g.MonthlyDays)
		monthOffset := pos / count
		rem := pos % count
		if rem < 0 {
			rem += count
			monthOffset--
		}
		return time.Date(start.Year(), start.Month()+time.Month(monthOffset), g.MonthlyDays[rem], 12, 0, 0, 0, loc), nil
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
		return start.AddDate(0, 0, days*offset), nil
	}
	sy, sm, sd := start.Date()
	first := time.Date(sy, sm+time.Month(months*offset), 1, 12, 0, 0, 0, loc)
	y, m, _ := first.Date()
	last := time.Date(y, m+1, 0, 12, 0, 0, 0, loc).Day()
	return time.Date(y, m, min(sd, last), 12, 0, 0, 0, loc), nil
}

// Each rate is the total across all shares, including increases before its start.
func phuongRate(g finance.PhuongGroup, round int) finance.PhuongRate {
	rate := finance.PhuongRate{Round: 1, Amount: g.Contribution * float64(max(1, g.ShareCount))}
	for _, r := range g.Rates {
		if r.Round > round {
			break
		}
		rate = r
	}
	return rate
}

func phuongRoundAmount(g finance.PhuongGroup, entries []finance.PhuongEntry, round int) float64 {
	rate := phuongRate(g, round)
	result := rate.Amount
	for _, e := range entries {
		if e.GroupID == g.ID && e.Kind == "payout" && e.Round >= rate.Round && e.Round < round && e.PostPayoutIncrement != nil {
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
			if e.CoversRound {
				return 0
			}
			result -= e.WithheldContribution
		}
	}
	return max(0, result)
}

// A confirmed actual payout supersedes the plan for that share, even if its round changed.
func phuongPendingPlans(g finance.PhuongGroup, entries []finance.PhuongEntry) []finance.PhuongPayoutPlan {
	plans := g.PayoutPlans
	if len(plans) == 0 && g.PayoutRound > 0 {
		p := finance.PhuongPayoutPlan{ShareIndex: 1, Round: g.PayoutRound}
		if g.PayoutExpected > 0 {
			v := g.PayoutExpected
			p.ExpectedNet = &v
		}
		plans = []finance.PhuongPayoutPlan{p}
	}
	out := []finance.PhuongPayoutPlan{}
	for _, p := range plans {
		settled := false
		for _, e := range entries {
			if e.GroupID == g.ID && e.Kind == "payout" && max(1, e.ShareIndex) == p.ShareIndex {
				settled = true
				break
			}
		}
		if !settled {
			out = append(out, p)
		}
	}
	return out
}

type phuongProjection struct {
	ConfirmedGross  float64                    `json:"confirmedGross"`
	ScenarioGross   float64                    `json:"scenarioGross"`
	ActualRemaining float64                    `json:"actualRemaining"`
	ExpectedOut     float64                    `json:"expectedOut"`
	ExpectedIn      float64                    `json:"expectedIn"`
	Uncertain       bool                       `json:"uncertain"`
	Payouts         []finance.PhuongPayoutPlan `json:"payouts"`
}

func phuongProjectRound(g finance.PhuongGroup, entries []finance.PhuongEntry, round int) phuongProjection {
	base := phuongRoundAmount(g, entries, round)
	result := phuongProjection{ConfirmedGross: base, ScenarioGross: base, ActualRemaining: phuongRoundRemaining(g, entries, round), Payouts: []finance.PhuongPayoutPlan{}}
	withheld := 0.0
	covered := false
	for _, p := range phuongPendingPlans(g, entries) {
		if p.Round >= phuongRate(g, round).Round && p.Round < round {
			if p.ExpectedIncrement != nil {
				result.ScenarioGross += *p.ExpectedIncrement
			} else {
				result.Uncertain = true
			}
		}
		if p.Round == round {
			result.Payouts = append(result.Payouts, p)
			if p.ExpectedNet != nil {
				result.ExpectedIn += *p.ExpectedNet
			} else {
				result.Uncertain = true
			}
			if p.ExpectedWithheld != nil {
				withheld += *p.ExpectedWithheld
			} else if !p.CoversRound {
				result.Uncertain = true
			}
			covered = covered || p.CoversRound
		}
	}
	result.ExpectedOut = max(0, result.ActualRemaining+result.ScenarioGross-base-withheld)
	for _, e := range entries {
		if e.GroupID == g.ID && e.Kind == "payout" && e.Round == round && e.CoversRound {
			covered = true
		}
	}
	if covered {
		result.ExpectedOut = 0
	}
	return result
}

// Gross nominal commitment, including contributions covered at payout.
func monthlyPhuongCommitment(d finance.Data, now time.Time) float64 {
	return phuongCommitments(d, now)[0]
}

func phuongCommitments(d finance.Data, now time.Time) (amount [3]float64) {
	entries := phuongThrough(d.PhuongEntries, now.Format(time.DateOnly))
	for _, g := range d.PhuongGroups {
		if g.Status != "active" {
			continue
		}
		for round := 1; round <= g.Rounds; round++ {
			day, err := phuongDate(g, round, now.Location())
			if err != nil {
				break
			}
			i := (day.Year()-now.Year())*12 + int(day.Month()-now.Month())
			if i >= len(amount) {
				break
			}
			if i >= 0 {
				amount[i] += phuongRoundAmount(g, entries, round)
			}
		}
	}
	return amount
}

func phuongRateText(g finance.PhuongGroup, round int) string {
	start, _ := phuongDate(g, round, spendZone)
	return fmt.Sprintf("%s · Từ kỳ %d (%s): tổng %s/kỳ. Giữ nguyên các lần đã góp, không ghi thu chi.", g.Name, round, start.Format("02/01/2006"), vnd(phuongRate(g, round).Amount))
}
