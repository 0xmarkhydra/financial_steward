package finance

import (
	"errors"
	"math"
)

// CardStatement is a verified statement and a chosen payment strategy for one
// billing period. It is not an actual payment or a live balance adjustment.
type CardStatement struct {
	Period           string  `json:"period"`
	DueDate          string  `json:"dueDate"`
	OverdueDate      string  `json:"overdueDate,omitempty"`
	StatementBalance float64 `json:"statementBalance"`
	MinimumDue       float64 `json:"minimumDue"`
	Method           string  `json:"method"`
	RolloverFee      float64 `json:"rolloverFee,omitempty"`
}

func ValidateCardStatements(d Debt) error {
	if len(d.CardStatements) > 600 || (len(d.CardStatements) > 0 && d.Kind != "card") {
		return errors.New("invalid card statements")
	}
	seen := map[string]bool{}
	for _, s := range d.CardStatements {
		if seen[s.Period] || len(s.Period) != 7 || !validDate(s.Period+"-01") ||
			!validDate(s.DueDate) || s.DueDate[:7] != s.Period ||
			(s.OverdueDate != "" && (!validDate(s.OverdueDate) || s.OverdueDate < s.DueDate)) ||
			!amount(s.StatementBalance) || !amount(s.MinimumDue) || s.MinimumDue > s.StatementBalance ||
			!amount(s.RolloverFee) || (s.Method != "minimum" && s.Method != "rollover") ||
			(s.Method == "minimum" && s.RolloverFee != 0) {
			return errors.New("invalid card statement")
		}
		seen[s.Period] = true
	}
	return nil
}

func CardStatementFor(d Debt, period string) (CardStatement, bool) {
	for _, s := range d.CardStatements {
		if s.Period == period {
			return s, true
		}
	}
	return CardStatement{}, false
}

// Legacy direct payments with explicitly allocated principal or interest count
// towards the bank minimum. A fee-only payment is not proof of bank credit.
func CardStatementPaid(d Debt, s CardStatement, payments []Payment, asOf string) float64 {
	var paid float64
	for _, p := range payments {
		if p.DebtID != d.ID || (asOf != "" && p.Date > asOf) {
			continue
		}
		period := p.Period
		if period == "" && len(p.Date) >= 7 {
			period = p.Date[:7]
		}
		if period != s.Period {
			continue
		}
		switch p.CardMethod {
		case "minimum":
			paid += p.Principal + p.Interest + p.Fee
		case "":
			paid += p.Principal + p.Interest
		}
	}
	return paid
}

func CardMinimumRemaining(d Debt, s CardStatement, payments []Payment, asOf string) float64 {
	return math.Max(0, s.MinimumDue-CardStatementPaid(d, s, payments, asOf))
}

// Only an explicitly classified, actual service fee reduces the rollover plan.
func CardRolloverFeeRemaining(d Debt, s CardStatement, payments []Payment, asOf string) float64 {
	left := s.RolloverFee
	for _, p := range payments {
		if p.DebtID == d.ID && p.Period == s.Period && p.CardMethod == "rollover" &&
			(asOf == "" || p.Date <= asOf) {
			left -= p.Fee
		}
	}
	return math.Max(0, left)
}
