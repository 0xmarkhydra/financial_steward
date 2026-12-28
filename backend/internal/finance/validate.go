package finance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/text/unicode/norm"
	"io"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const MaxRecords = 100000
const maxAmount = float64(9_000_000_000_000_000)

type Installment struct {
	Date      string  `json:"date"`
	Principal float64 `json:"principal"`
	Interest  float64 `json:"interest"`
	Fee       float64 `json:"fee"`
}
type PayoffTerms struct {
	Percent  float64 `json:"percent"`
	Verified bool    `json:"verified"`
	Source   string  `json:"source"`
}
type Debt struct {
	AtStatement      PriorPaid           `json:"-"`
	Statement        *DebtReconciliation `json:"-"`
	DueDayHistory    []DueDayChange      `json:"dueDayHistory,omitempty"`
	Wallet           string              `json:"wallet,omitempty"`
	FixedPlan        *FixedPlan          `json:"fixedPlan,omitempty"`
	InterestFree     bool                `json:"interestFree,omitempty"`
	CardStatements   []CardStatement     `json:"cardStatements,omitempty"`
	Origin           string              `json:"origin,omitempty"`
	CashReceived     float64             `json:"cashReceived,omitempty"`
	RepaymentType    string              `json:"repaymentType,omitempty"`
	Installments     []Installment       `json:"installments,omitempty"`
	PayoffTerms      *PayoffTerms        `json:"payoffTerms,omitempty"`
	ID               string              `json:"id"`
	Name             string              `json:"name"`
	Lender           string              `json:"lender"`
	Kind             string              `json:"kind"`
	Original         float64             `json:"original"`
	Balance          float64             `json:"balance"`
	APR              float64             `json:"apr"`
	Minimum          float64             `json:"minimum"`
	DueDay           int                 `json:"dueDay"`
	InterestDueDay   int                 `json:"interestDueDay,omitempty"`
	InterestExpected float64             `json:"interestExpected,omitempty"`
	CreatedAt        string              `json:"createdAt"`
	Note             string              `json:"note"`
}

// DebtReconciliation is a statement adjustment, not a payment or cash flow.
type DebtReconciliation struct {
	PaidPeriods  int     `json:"paidPeriods,omitempty"`
	TotalPeriods int     `json:"totalPeriods,omitempty"`
	NextDueDate  string  `json:"nextDueDate,omitempty"`
	NextAmount   float64 `json:"nextAmount,omitempty"`
	ID           string  `json:"id"`
	DebtID       string  `json:"debtId"`
	AsOf         string  `json:"asOf"`
	Before       float64 `json:"before"`
	After        float64 `json:"after"`
	Source       string  `json:"source"`
}
type Transaction struct {
	OriginalCurrency string  `json:"originalCurrency,omitempty"`
	OriginalAmount   string  `json:"originalAmount,omitempty"`
	CardID           string  `json:"cardId,omitempty"`
	Wallet           string  `json:"wallet,omitempty"`
	RefundOf         string  `json:"refundOf,omitempty"`
	ID               string  `json:"id"`
	Type             string  `json:"type"`
	Amount           float64 `json:"amount"`
	Category         string  `json:"category"`
	Date             string  `json:"date"`
	Note             string  `json:"note"`
	Need             string  `json:"need,omitempty"`
	Trigger          string  `json:"trigger,omitempty"`
}

// Refunds reverse spending, including refunds credited directly to a card.
func (t Transaction) Spending() float64 {
	if t.RefundOf != "" {
		return -t.Amount
	}
	if t.Type == "expense" {
		return t.Amount
	}
	return 0
}

type Payment struct {
	Wallet     string  `json:"wallet,omitempty"`
	CardMethod string  `json:"cardMethod,omitempty"`
	ID         string  `json:"id"`
	DebtID     string  `json:"debtId"`
	Date       string  `json:"date"`
	Period     string  `json:"period,omitempty"`
	Principal  float64 `json:"principal"`
	Interest   float64 `json:"interest"`
	Fee        float64 `json:"fee"`
	Note       string  `json:"note"`
}
type SavingsGoal struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Target  float64 `json:"target"`
	Saved   float64 `json:"saved"`
	DueDate string  `json:"dueDate,omitempty"`
}

type Budget struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

// Kept apart from monthly budgets so older clients never read a weekly cap as a monthly one.
type PeriodBudget struct {
	Category string  `json:"category"`
	Period   string  `json:"period"` // day or week (Monday to Sunday, Vietnam time)
	Limit    float64 `json:"limit"`
}
type ExpenseAlias struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}
type Category struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Archived   bool   `json:"archived,omitempty"`
	MergedInto string `json:"mergedInto,omitempty"`
}
type Preferences struct {
	// Empty means VND. Amounts are whole smallest units: đồng, or cents.
	Currency       string         `json:"currency,omitempty"`
	Categories     []Category     `json:"categories,omitempty"`
	ExpenseAliases []ExpenseAlias `json:"expenseAliases,omitempty"`
	DefaultWallet  string         `json:"defaultWallet,omitempty"`
	PlanConfigured bool           `json:"planConfigured,omitempty"`
	MonthlyIncome  float64        `json:"monthlyIncome"`
	Essentials     float64        `json:"essentials"`
	Reserve        float64        `json:"reserve"`
	ReservePercent int            `json:"reservePercent,omitempty"`
	Strategy       string         `json:"strategy"`
}

func PercentReserve(income float64, percent int) float64 {
	return float64((int64(income)*int64(percent) + 99) / 100)
}

func (p Preferences) ReserveFor(income float64) float64 {
	if p.ReservePercent > 0 {
		return PercentReserve(income, p.ReservePercent)
	}
	return p.Reserve
}

func (p *Preferences) SetMonthlyIncome(income float64) {
	p.MonthlyIncome = income
	p.Reserve = p.ReserveFor(income)
}

type Rollover struct {
	ID          string  `json:"id"`
	DebtID      string  `json:"debtId"`
	Kind        string  `json:"kind"`
	DueDate     string  `json:"dueDate"`
	Amount      float64 `json:"amount"`
	Fee         float64 `json:"fee"`
	Funding     string  `json:"funding"`
	Status      string  `json:"status"`
	CompletedAt string  `json:"completedAt"`
	Note        string  `json:"note"`
}
type PhuongPayoutPlan struct {
	ShareIndex        int      `json:"shareIndex"`
	Round             int      `json:"round"`
	ExpectedNet       *float64 `json:"expectedNet,omitempty"`
	ExpectedIncrement *float64 `json:"expectedIncrement,omitempty"`
	ExpectedWithheld  *float64 `json:"expectedWithheld,omitempty"`
	CoversRound       bool     `json:"coversRound,omitempty"`
}
type PhuongRate struct {
	Round  int     `json:"round"`
	Amount float64 `json:"amount"`
}

type PhuongGroup struct {
	Rates          []PhuongRate       `json:"rates,omitempty"`
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	Organizer      string             `json:"organizer"`
	Role           string             `json:"role"`
	Contribution   float64            `json:"contribution"`
	Cycle          string             `json:"cycle"`
	IntervalDays   int                `json:"intervalDays,omitempty"`
	IntervalMonths int                `json:"intervalMonths,omitempty"`
	ShareCount     int                `json:"shareCount,omitempty"`
	AnchorRound    int                `json:"anchorRound,omitempty"`
	MonthlyDays    []int              `json:"monthlyDays,omitempty"`
	PayoutPlans    []PhuongPayoutPlan `json:"payoutPlans,omitempty"`
	StartDate      string             `json:"startDate"`
	Rounds         int                `json:"rounds"`
	PayoutRound    int                `json:"payoutRound,omitempty"`
	PayoutExpected float64            `json:"payoutExpected,omitempty"`
	Status         string             `json:"status"`
	Note           string             `json:"note"`
}
type PhuongEntry struct {
	Wallet               string   `json:"wallet,omitempty"`
	ID                   string   `json:"id"`
	GroupID              string   `json:"groupId"`
	ShareIndex           int      `json:"shareIndex,omitempty"`
	PostPayoutIncrement  *float64 `json:"postPayoutIncrement,omitempty"`
	WithheldContribution float64  `json:"withheldContribution,omitempty"`
	CoversRound          bool     `json:"coversRound,omitempty"`
	Date                 string   `json:"date"`
	Round                int      `json:"round"`
	Kind                 string   `json:"kind"`
	Amount               float64  `json:"amount"`
	Note                 string   `json:"note"`
}
type AgentMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt"`
}
type CashPlan struct {
	SeriesID            string  `json:"seriesId,omitempty"`
	ID                  string  `json:"id"`
	Title               string  `json:"title"`
	Direction           string  `json:"direction"`
	Amount              float64 `json:"amount"`
	DueDate             string  `json:"dueDate"`
	Status              string  `json:"status"`
	Note                string  `json:"note"`
	CompletedAt         string  `json:"completedAt,omitempty"`
	LinkedTransactionID string  `json:"linkedTransactionId,omitempty"`
}
type LoanReceipt struct {
	Wallet   string  `json:"wallet,omitempty"`
	Interest float64 `json:"interest,omitempty"`
	ID       string  `json:"id"`
	Amount   float64 `json:"amount"`
	Date     string  `json:"date"`
}

// For opening receivables Date tracks registration, not disbursement.
func (l Receivable) DateLabel() string {
	if l.Origin == "opening" {
		return "Nợ từ trước"
	}
	return l.Date
}

type Receivable struct {
	Origin   string        `json:"origin,omitempty"`
	BillID   string        `json:"billId,omitempty"`
	CardID   string        `json:"cardId,omitempty"`
	Wallet   string        `json:"wallet,omitempty"`
	ID       string        `json:"id"`
	Borrower string        `json:"borrower"`
	Amount   float64       `json:"amount"`
	Date     string        `json:"date"`
	DueDate  string        `json:"dueDate,omitempty"`
	Note     string        `json:"note"`
	Receipts []LoanReceipt `json:"receipts"`
}
type CashOpening struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
}
type Transfer struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Fee    int64  `json:"fee"`
	Date   string `json:"date"`
}
type Data struct {
	Investments         []Investment         `json:"investments,omitempty"`
	DebtReconciliations []DebtReconciliation `json:"debtReconciliations,omitempty"`
	SavingsGoals        []SavingsGoal        `json:"savingsGoals,omitempty"`
	WalletOpenings      []WalletOpening      `json:"walletOpenings,omitempty"`
	Transfers           []Transfer           `json:"transfers,omitempty"`
	CashOpening         *CashOpening         `json:"cashOpening,omitempty"`
	Receivables         []Receivable         `json:"receivables,omitempty"`
	Version             int                  `json:"version"`
	Debts               []Debt               `json:"debts"`
	Transactions        []Transaction        `json:"transactions"`
	Payments            []Payment            `json:"payments"`
	Budgets             []Budget             `json:"budgets"`
	PeriodBudgets       []PeriodBudget       `json:"periodBudgets,omitempty"`
	Rollovers           []Rollover           `json:"rollovers,omitempty"`
	PhuongGroups        []PhuongGroup        `json:"phuongGroups,omitempty"`
	PhuongEntries       []PhuongEntry        `json:"phuongEntries,omitempty"`
	AgentChat           []AgentMessage       `json:"agentChat,omitempty"`
	CashPlans           []CashPlan           `json:"cashPlans,omitempty"`
	Preferences         Preferences          `json:"preferences"`
}

// BookCurrencies lists what a whole book may be kept in.
var BookCurrencies = []string{"VND", "USD", "EUR", "CNY", "RUB"}

// HasMoney reports whether any amount would change meaning in another currency.
func (d Data) HasMoney() bool {
	return d.CashOpening != nil || len(d.Investments)+len(d.SavingsGoals)+len(d.WalletOpenings)+len(d.Transfers)+len(d.Receivables)+len(d.Debts)+len(d.DebtReconciliations)+
		len(d.Transactions)+len(d.Payments)+len(d.Budgets)+len(d.PeriodBudgets)+len(d.Rollovers)+len(d.PhuongGroups)+len(d.PhuongEntries)+len(d.CashPlans) > 0 ||
		d.Preferences.MonthlyIncome+d.Preferences.Essentials+d.Preferences.Reserve > 0
}

func Empty() Data {
	return Data{Version: 1, Debts: []Debt{}, Transactions: []Transaction{}, Payments: []Payment{}, Budgets: []Budget{}, Preferences: Preferences{Strategy: "avalanche"}}
}

var legacyShare = regexp.MustCompile(`^([1-9]|1[0-2])$`)

func Decode(raw []byte) (Data, error) {
	var d Data
	// Large JSONB books otherwise repeatedly copy the whole transaction slice.
	// This is only a bounded capacity hint, never a substitute for validation.
	if len(raw) >= 256<<10 {
		if n := bytes.Count(raw, []byte(`"type":`)); n > 0 {
			d.Transactions = make([]Transaction, 0, min(n+12, len(raw)/64, MaxRecords))
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, errors.New("invalid JSON")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return d, errors.New("invalid trailing JSON")
	}
	// Early split bills used <transaction UUID>-<share number> without billId.
	if len(d.Receivables) > 0 {
		legacy := map[string]Transaction{}
		for _, t := range d.Transactions {
			if len(t.ID) == 36 && t.Note == "Chia hóa đơn" && t.Type == "expense" {
				legacy[t.ID] = t
			}
		}
		for i, r := range d.Receivables {
			if r.BillID != "" || len(r.ID) < 38 || r.ID[36] != '-' || !strings.HasPrefix(r.Note, "Chia hóa đơn · ") {
				continue
			}
			if t, ok := legacy[r.ID[:36]]; ok && t.Date == r.Date && t.Wallet == r.Wallet && t.CardID == r.CardID && legacyShare.MatchString(r.ID[37:]) {
				d.Receivables[i].BillID = t.ID
			}
		}
	}
	if err := d.Validate(); err != nil {
		return d, err
	}
	for _, debt := range d.Debts {
		if p := debt.FixedPlan; p != nil {
			p.EstimatedAnnualRate = p.AnnualRate(p.Principal(debt.Original), debt.Minimum)
		}
	}
	return d, nil
}
func amount(n float64) bool {
	return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= maxAmount && math.Trunc(n) == n
}
func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}
func unique(m map[string]bool, id string) bool {
	if id == "" || len(id) > 100 || m[id] {
		return false
	}
	m[id] = true
	return true
}

var aliasLabel = regexp.MustCompile(`^[\p{L}][\p{L}\p{N} &/\-]{1,48}$`)

func (d Data) Validate() error {
	if d.Version != 1 {
		return errors.New("unsupported data version")
	}
	if len(d.Debts) > 10000 || len(d.Transactions) > MaxRecords || len(d.Payments) > MaxRecords || len(d.Budgets) > 1000 {
		return errors.New("too many records")
	}
	if d.CashOpening != nil && (!validDate(d.CashOpening.Date) || !amount(d.CashOpening.Amount)) {
		return errors.New("invalid opening cash")
	}
	if len(d.SavingsGoals) > 100 {
		return errors.New("too many savings goals")
	}
	goalIDs, names := map[string]bool{}, map[string]bool{}
	var allocated float64
	for _, g := range d.SavingsGoals {
		allocated += g.Saved
		if !unique(goalIDs, g.ID) || !unique(names, strings.ToLower(g.Name)) || strings.Join(strings.Fields(g.Name), " ") != g.Name || !amount(g.Target) || g.Target == 0 || !amount(g.Saved) || allocated > maxAmount || g.DueDate != "" && !validDate(g.DueDate) {
			return errors.New("invalid savings goal")
		}
	}
	if err := d.validateWallets(); err != nil {
		return err
	}
	p := d.Preferences
	if p.Currency != "" && !slices.Contains(BookCurrencies, p.Currency) {
		return errors.New("invalid currency")
	}
	if len(p.Categories) > 2000 {
		return errors.New("too many managed categories")
	}
	categoryIDs := map[string]bool{}
	for _, c := range p.Categories {
		if !unique(categoryIDs, c.ID) || c.Kind != "expense" && c.Kind != "income" || c.Name == "" || len(c.Name) > 100 || c.MergedInto != "" && !c.Archived {
			return errors.New("invalid managed category")
		}
	}
	if len(p.ExpenseAliases) > 50 {
		return errors.New("too many expense aliases")
	}
	names = map[string]bool{}
	for _, rule := range p.ExpenseAliases {
		key := strings.ToLower(norm.NFC.String(rule.Name))
		if !aliasLabel.MatchString(rule.Name) || !ValidWallet(rule.Name) || names[key] || len(rule.Group+" > "+rule.Name) > 100 {
			return errors.New("invalid expense alias")
		}
		names[key] = true
		path := map[string]bool{key: true}
		for _, part := range strings.Split(rule.Group, " > ") {
			node := strings.ToLower(norm.NFC.String(part))
			if !aliasLabel.MatchString(part) || !ValidWallet(part) || path[node] {
				return errors.New("invalid expense group")
			}
			path[node] = true
		}
	}
	if !amount(p.MonthlyIncome) || !amount(p.Essentials) || !amount(p.Reserve) || (p.Strategy != "avalanche" && p.Strategy != "snowball") {
		return errors.New("invalid preferences")
	}
	if p.ReservePercent < 0 || p.ReservePercent > 100 || p.ReservePercent > 0 && p.Reserve != PercentReserve(p.MonthlyIncome, p.ReservePercent) {
		return errors.New("invalid percentage reserve")
	}
	ids := make(map[string]bool, len(d.Debts))
	totals := map[string]float64{}
	renewed := map[string]*FixedPlan{}
	prior := map[string]PriorPaid{}
	for _, v := range d.Debts {
		if v.FixedPlan != nil && v.FixedPlan.PriorPaid != nil {
			renewed[v.ID] = v.FixedPlan
		}
		if !unique(ids, v.ID) || strings.TrimSpace(v.Name) == "" || len(v.Name) > 140 || len(v.Lender) > 140 || len(v.Note) > 2000 || !validDate(v.CreatedAt) ||
			!amount(v.Original) || !amount(v.Balance) || (v.Kind != "card" && v.Balance > v.Original) || !amount(v.Minimum) || v.APR < 0 || v.APR > 1000 || math.IsNaN(v.APR) || math.IsInf(v.APR, 0) || v.DueDay < 0 || v.DueDay > 31 ||
			(v.DueDay == 0 && (v.RepaymentType != "flexible" || v.Minimum != 0 || v.Kind == "card" || v.Kind == "installment" || len(v.Installments) > 0)) ||
			(v.InterestFree && (v.APR != 0 || v.InterestExpected != 0 || v.InterestDueDay != 0 || v.RepaymentType == "interest_only")) ||
			(v.InterestDueDay != 0 && (v.InterestDueDay < 1 || v.InterestDueDay > 31)) || !amount(v.InterestExpected) {
			return fmt.Errorf("invalid debt record")
		}
		switch v.Origin {
		case "", "opening_spent", "opening_remaining", "non_cash":
			if v.CashReceived != 0 || v.Wallet != "" {
				return errors.New("historical or noncash debt must not create cash")
			}
		case "new_cash":
			if !amount(v.CashReceived) || v.CashReceived <= 0 || v.CashReceived > v.Original {
				return errors.New("invalid debt disbursement")
			}
		default:
			return errors.New("invalid debt origin")
		}
		switch v.RepaymentType {
		case "", "interest_only", "installment", "flexible":
		default:
			return errors.New("invalid repayment type")
		}
		if err := ValidateCardStatements(v); err != nil {
			return err
		}
		if err := ValidateInstallmentTerms(v); err != nil {
			return err
		}
		switch v.Kind {
		case "bank", "card", "personal", "installment", "other":
		default:
			return errors.New("invalid debt kind")
		}
	}
	debtIDs := ids
	ids = make(map[string]bool, len(d.Transactions)+len(d.Transfers))
	cards := map[string]string{}
	for _, debt := range d.Debts {
		if debt.Kind == "card" {
			cards[debt.ID] = debt.CreatedAt
		}
	}
	bills := map[string]Transaction{}
	for _, r := range d.Receivables {
		if r.BillID != "" {
			bills[r.BillID] = Transaction{}
		}
	}
	refunds := map[string]int64{}
	for _, v := range d.Transactions {
		if v.OriginalAmount != "" || v.OriginalCurrency != "" {
			if v.RefundOf != "" || !ValidOriginal(v.OriginalCurrency, v.OriginalAmount) {
				return errors.New("invalid foreign transaction")
			}
		}
		if _, ok := bills[v.ID]; ok {
			bills[v.ID] = v
		}
		if v.CardID != "" {
			if start, ok := cards[v.CardID]; !ok || v.Date < start || v.Wallet != "" || v.Spending() == 0 {
				return errors.New("invalid credit card purchase")
			}
			totals[v.CardID] -= v.Spending()
		}
		if v.RefundOf != "" {
			if v.Type != "income" || !amount(v.Amount) {
				return errors.New("invalid refund")
			}
			refunds[v.RefundOf] = 0
		}
		if !unique(ids, v.ID) || !validDate(v.Date) || !amount(v.Amount) || v.Amount == 0 || len(v.Note) > 2000 || v.Category == "" || len(v.Category) > 100 || (v.Type != "income" && v.Type != "expense") ||
			(v.Need != "" && (v.Spending() == 0 || (v.Need != "essential" && v.Need != "flexible"))) ||
			(v.Trigger != "" && (v.Spending() == 0 || (v.Trigger != "planned" && v.Trigger != "impulse" && v.Trigger != "promotion" && v.Trigger != "emotion" && v.Trigger != "social"))) {
			return errors.New("invalid transaction record")
		}
	}
	if err := d.validateInvestments(ids); err != nil {
		return err
	}
	if len(d.Transfers) > 10000 {
		return errors.New("too many transfers")
	}
	for _, v := range d.Transfers {
		if !unique(ids, v.ID) || !validDate(v.Date) || v.Amount <= 0 || v.Fee < 0 || v.Amount > 9000000000000000-v.Fee || !ValidTransferAccounts(v.From, v.To) {
			return errors.New("invalid transfer")
		}
	}
	if len(refunds) > 0 {
		originals := map[string]Transaction{}
		for _, v := range d.Transactions {
			if _, ok := refunds[v.ID]; ok && v.Type == "expense" {
				originals[v.ID] = v
			}
		}
		for _, v := range d.Transactions {
			if v.RefundOf == "" {
				continue
			}
			orig, ok := originals[v.RefundOf]
			refunds[v.RefundOf] += int64(v.Amount)
			if !ok || v.CardID != orig.CardID || v.Date < orig.Date || v.Category != orig.Category || v.Trigger != orig.Trigger || v.Need != orig.Need || refunds[v.RefundOf] > int64(orig.Amount) {
				return errors.New("refund does not match expense")
			}
		}
	}
	ids = make(map[string]bool, len(d.Payments))
	for _, v := range d.Payments {
		if !unique(ids, v.ID) || !validDate(v.Date) || (v.Period != "" && (len(v.Period) != 7 || v.Period[4] != '-' || !validDate(v.Period+"-01"))) || !amount(v.Principal) || !amount(v.Interest) || !amount(v.Fee) || (v.Principal+v.Interest+v.Fee) <= 0 || len(v.Note) > 2000 {
			return errors.New("invalid payment record")
		}
		if !debtIDs[v.DebtID] {
			return errors.New("payment references missing debt")
		}
		if v.CardMethod != "" {
			if v.Period == "" || (v.CardMethod != "minimum" && v.CardMethod != "rollover") || (v.CardMethod == "rollover" && (v.Principal != 0 || v.Interest != 0)) {
				return errors.New("invalid card payment method")
			}
			if _, ok := cards[v.DebtID]; !ok {
				return errors.New("card payment references non-card debt")
			}
		}
		totals[v.DebtID] += v.Principal
		if plan := renewed[v.DebtID]; plan != nil && v.BeforePeriod(plan.FirstDueDate) {
			paid := prior[v.DebtID]
			paid.Add(v)
			prior[v.DebtID] = paid
		}
	}
	for _, l := range d.Receivables {
		if l.CardID != "" {
			if start, ok := cards[l.CardID]; !ok || l.Date < start || l.Wallet != "" {
				return errors.New("invalid credit card receivable")
			}
			totals[l.CardID] -= l.Amount
		}
	}
	if err := d.validateDebtReconciliations(totals); err != nil {
		return err
	}
	for _, v := range d.Debts {
		if plan := renewed[v.ID]; plan != nil && prior[v.ID] != *plan.PriorPaid {
			return errors.New("prior payments do not match replacement schedule")
		}
		if delta := math.Abs((v.Balance + totals[v.ID]) - v.Original); delta > 1 || (v.Kind == "card" && delta != 0) {
			return errors.New("debt principal does not reconcile with payment history")
		}
	}
	ids = map[string]bool{}
	if len(d.Rollovers) > 10000 {
		return errors.New("too many rollover records")
	}
	for _, v := range d.Rollovers {
		if !unique(ids, v.ID) || !debtIDs[v.DebtID] || !validDate(v.DueDate) || !amount(v.Amount) || v.Amount == 0 || !amount(v.Fee) || len(v.Note) > 2000 || (v.CompletedAt != "" && !validDate(v.CompletedAt)) {
			return errors.New("invalid rollover")
		}
		if v.Kind != "card" && v.Kind != "loan" {
			return errors.New("invalid rollover kind")
		}
		if v.Funding != "own" && v.Funding != "bank_transfer" && v.Funding != "refinance" && v.Funding != "other" {
			return errors.New("invalid rollover funding")
		}
		if v.Status != "planned" && v.Status != "completed" && v.Status != "cancelled" {
			return errors.New("invalid rollover status")
		}
	}
	if len(d.PhuongGroups) > 500 || len(d.PhuongEntries) > 20000 || len(d.AgentChat) > 150 {
		return errors.New("too many phuong or chat records")
	}
	ids = map[string]bool{}
	groups := map[string]int{}
	groupShares := map[string]int{}
	payoutShares := map[string]map[int]bool{}
	for _, v := range d.PhuongGroups {
		if !unique(ids, v.ID) || strings.TrimSpace(v.Name) == "" || len(v.Name) > 140 || len(v.Organizer) > 140 || !amount(v.Contribution) || v.Contribution <= 0 || (v.StartDate != "" && !validDate(v.StartDate)) || (v.Status != "draft" && (!validDate(v.StartDate) || v.Rounds < 1)) || v.Rounds < 0 || v.Rounds > 520 || v.PayoutRound < 0 || (v.Rounds > 0 && v.PayoutRound > v.Rounds) || !amount(v.PayoutExpected) || len(v.Note) > 2000 {
			return errors.New("invalid phuong group")
		}
		if v.Cycle != "daily" && v.Cycle != "weekly" && v.Cycle != "monthly" {
			return errors.New("invalid phuong cycle")
		}
		if v.IntervalDays < 0 || v.IntervalDays > 3660 || v.IntervalMonths < 0 || v.IntervalMonths > 120 || (v.IntervalDays > 0 && v.IntervalMonths > 0) || v.ShareCount < 0 || v.ShareCount > 520 || (v.Rounds > 0 && v.ShareCount > v.Rounds) || !amount(v.Contribution*float64(max(1, v.ShareCount))) {
			return errors.New("invalid phuong interval or shares")
		}
		lastRound := 0
		for _, rate := range v.Rates {
			if rate.Round <= lastRound || rate.Round > v.Rounds || !amount(rate.Amount) || rate.Amount <= 0 {
				return errors.New("invalid phuong contribution schedule")
			}
			lastRound = rate.Round
		}
		if v.AnchorRound < 0 || v.AnchorRound > 520 || (v.Rounds > 0 && v.AnchorRound > v.Rounds) {
			return errors.New("invalid phuong anchor")
		}
		if len(v.MonthlyDays) > 0 {
			if v.IntervalDays > 0 || v.IntervalMonths > 0 || len(v.MonthlyDays) > 31 {
				return errors.New("conflicting phuong schedule")
			}
			prev := 0
			for _, day := range v.MonthlyDays {
				if day <= prev || day > 28 {
					return errors.New("monthly days must be increasing, 1–28")
				}
				prev = day
			}
			if v.StartDate != "" {
				t, _ := time.Parse("2006-01-02", v.StartDate)
				found := false
				for _, day := range v.MonthlyDays {
					if day == t.Day() {
						found = true
					}
				}
				if !found {
					return errors.New("anchor date not in monthly days")
				}
			}
		}
		planned := map[int]bool{}
		for _, p := range v.PayoutPlans {
			if p.ShareIndex < 1 || p.ShareIndex > max(1, v.ShareCount) || planned[p.ShareIndex] || p.Round < 1 || p.Round > 520 || (v.Rounds > 0 && p.Round > v.Rounds) || (p.ExpectedNet != nil && (!amount(*p.ExpectedNet) || *p.ExpectedNet <= 0)) || (p.ExpectedIncrement != nil && !amount(*p.ExpectedIncrement)) || (p.ExpectedWithheld != nil && !amount(*p.ExpectedWithheld)) || (p.CoversRound && p.ExpectedNet == nil) {
				return errors.New("invalid phuong payout plan")
			}
			planned[p.ShareIndex] = true
		}
		if len(v.PayoutPlans) > 0 && (v.PayoutRound != 0 || v.PayoutExpected != 0) {
			return errors.New("legacy and per-share payout plans conflict")
		}
		if v.Role != "member" && v.Role != "organizer" {
			return errors.New("invalid phuong role")
		}
		if v.Status != "active" && v.Status != "paused" && v.Status != "completed" && v.Status != "draft" {
			return errors.New("invalid phuong status")
		}
		groups[v.ID] = v.Rounds
		if v.Status == "draft" {
			groups[v.ID] = 0
		}
		groupShares[v.ID] = max(1, v.ShareCount)
		payoutShares[v.ID] = map[int]bool{}
	}
	ids = map[string]bool{}
	for _, v := range d.PhuongEntries {
		if !unique(ids, v.ID) || !validDate(v.Date) || !amount(v.Amount) || v.Amount <= 0 || v.Round < 1 || v.Round > groups[v.GroupID] || len(v.Note) > 2000 {
			return errors.New("invalid phuong event")
		}
		if v.Kind != "contribution" && v.Kind != "payout" && v.Kind != "fee" {
			return errors.New("invalid phuong event kind")
		}
		if v.ShareIndex < 0 || v.ShareIndex > groupShares[v.GroupID] || !amount(v.WithheldContribution) || (v.PostPayoutIncrement != nil && !amount(*v.PostPayoutIncrement)) {
			return errors.New("invalid phuong share or payout amount")
		}
		if v.Kind != "payout" && (v.ShareIndex != 0 || v.PostPayoutIncrement != nil || v.WithheldContribution != 0 || v.CoversRound) {
			return errors.New("payout metadata on non-payout event")
		}
		if v.Kind == "payout" {
			if groupShares[v.GroupID] > 1 && (v.ShareIndex == 0 || v.PostPayoutIncrement == nil) {
				return errors.New("multi-share payout requires share and confirmed increment")
			}
			if v.ShareIndex > 0 || v.PostPayoutIncrement != nil {
				idx := max(1, v.ShareIndex)
				if payoutShares[v.GroupID][idx] {
					return errors.New("duplicate share payout")
				}
				payoutShares[v.GroupID][idx] = true
			}
		}
	}
	ids = map[string]bool{}
	for _, v := range d.AgentChat {
		if !unique(ids, v.ID) || !validDate(v.CreatedAt) || len(v.Content) == 0 || len(v.Content) > 5000 || (v.Role != "user" && v.Role != "assistant") {
			return errors.New("invalid chat message")
		}
	}
	if len(d.CashPlans) > 10000 {
		return errors.New("too many planned cashflows")
	}
	ids = map[string]bool{}
	for _, v := range d.CashPlans {
		if len(v.SeriesID) > 100 || strings.TrimSpace(v.SeriesID) != v.SeriesID {
			return errors.New("invalid plan series")
		}
		if !unique(ids, v.ID) || strings.TrimSpace(v.Title) == "" || len(v.Title) > 140 || !amount(v.Amount) || v.Amount == 0 || !validDate(v.DueDate) || len(v.Note) > 2000 || (v.CompletedAt != "" && !validDate(v.CompletedAt)) || (v.LinkedTransactionID != "" && len(v.LinkedTransactionID) > 100) {
			return errors.New("invalid planned cashflow")
		}
		if v.Direction != "in" && v.Direction != "out" {
			return errors.New("invalid cashflow direction")
		}
		if v.Status != "planned" && v.Status != "completed" && v.Status != "cancelled" {
			return errors.New("invalid cashflow status")
		}
		if v.LinkedTransactionID != "" && v.Status != "completed" {
			return errors.New("linked transaction without completion")
		}
	}
	ids = map[string]bool{}
	receiptIDs := map[string]bool{}
	if len(d.Receivables) > 10000 {
		return errors.New("too many receivables")
	}
	for _, l := range d.Receivables {
		if l.BillID != "" {
			t := bills[l.BillID]
			if t.Type != "expense" || t.Date != l.Date || t.CardID != l.CardID || t.Wallet != l.Wallet {
				return errors.New("invalid shared bill link")
			}
		}
		if l.Origin != "" && (l.Origin != "opening" || l.BillID != "" || l.CardID != "" || l.Wallet != "") {
			return errors.New("invalid receivable origin")
		}
		if !unique(ids, l.ID) || strings.TrimSpace(l.Borrower) == "" || len(l.Borrower) > 140 || !amount(l.Amount) || l.Amount <= 0 || !validDate(l.Date) || len(l.Note) > 2000 || (l.DueDate != "" && (!validDate(l.DueDate) || (l.Origin != "opening" && l.DueDate < l.Date))) || len(l.Receipts) > 10000 {
			return errors.New("invalid receivable")
		}
		left := l.Amount
		for _, p := range l.Receipts {
			if !unique(receiptIDs, p.ID) || !amount(p.Amount) || !amount(p.Interest) || !amount(p.Amount+p.Interest) || p.Amount+p.Interest == 0 || !validDate(p.Date) || (l.Origin != "opening" && p.Date < l.Date) || p.Amount > left {
				return errors.New("invalid loan receipt")
			}
			left -= p.Amount
		}
	}
	ids = map[string]bool{}
	for _, v := range d.Budgets {
		if v.Category == "" || len(v.Category) > 100 || !unique(ids, v.Category) || !amount(v.Limit) {
			return errors.New("invalid budget record")
		}
	}
	if len(d.PeriodBudgets) > 40 {
		return errors.New("too many period budgets")
	}
	ids = map[string]bool{}
	for _, v := range d.PeriodBudgets {
		if strings.TrimSpace(v.Category) == "" || len(v.Category) > 100 || v.Period != "day" && v.Period != "week" || !unique(ids, v.Period+":"+v.Category) || !amount(v.Limit) || v.Limit <= 0 {
			return errors.New("invalid period budget record")
		}
	}
	return nil
}

// validateDebtReconciliations rejects changes to payment history which would
// silently count a statement adjustment twice. Such changes need a new review.
func (d Data) validateDebtReconciliations(totals map[string]float64) error {
	if len(d.DebtReconciliations) > MaxRecords {
		return errors.New("too many debt reconciliations")
	}
	if len(d.DebtReconciliations) == 0 {
		return nil
	}
	debts := make(map[string]Debt, len(d.Debts))
	for _, debt := range d.Debts {
		debts[debt.ID] = debt
	}
	payments := make(map[string][]Payment)
	for _, payment := range d.Payments {
		payments[payment.DebtID] = append(payments[payment.DebtID], payment)
	}
	for id := range payments {
		sort.Slice(payments[id], func(i, j int) bool { return payments[id][i].Date < payments[id][j].Date })
	}
	ids := map[string]bool{}
	last := map[string]string{}
	indexes := map[string]int{}
	balances := map[string]float64{}
	for _, r := range d.DebtReconciliations {
		debt, found := debts[r.DebtID]
		if !unique(ids, r.ID) || !found || debt.Kind == "card" || !validDate(r.AsOf) || r.AsOf < debt.CreatedAt || r.AsOf <= last[r.DebtID] || !amount(r.Before) || !amount(r.After) || r.After > debt.Original || strings.TrimSpace(r.Source) == "" || len(r.Source) > 2000 {
			return errors.New("invalid debt reconciliation")
		}
		if r.NextDueDate != "" || r.NextAmount != 0 || r.PaidPeriods != 0 || r.TotalPeriods != 0 {
			next, err := time.Parse(time.DateOnly, r.NextDueDate)
			// A later schedule change supersedes the date, not the statement evidence.
			rescheduled := false
			for _, change := range debt.DueDayHistory {
				if change.FromMonth <= next.Format("2006-01") && change.ChangedOn >= r.AsOf && change.ChangedOn <= r.NextDueDate {
					rescheduled = true
				}
			}
			if err != nil || r.NextDueDate < r.AsOf || r.After <= 0 || r.PaidPeriods < 0 || r.TotalPeriods <= r.PaidPeriods || r.TotalPeriods > 600 || !amount(r.NextAmount) || r.NextAmount <= 0 || debt.RepaymentType != "installment" || !rescheduled && DueInMonth(next, debt.DueDayForMonth(next)) != r.NextDueDate {
				return errors.New("invalid installment statement")
			}
		}
		if r.NextDueDate != "" && (debt.FixedPlan != nil || len(debt.Installments) > 0) {
			if _, ok := debt.ContractRemainder(r); !ok {
				return errors.New("statement conflicts with contract schedule")
			}
			if r.After > r.Before {
				return errors.New("statement would restore settled principal")
			}
		}
		balance := debt.Original
		if last[r.DebtID] != "" {
			balance = balances[r.DebtID]
		}
		rows := payments[r.DebtID]
		idx := indexes[r.DebtID]
		for idx < len(rows) && rows[idx].Date <= r.AsOf {
			balance -= rows[idx].Principal
			idx++
		}
		if balance != r.Before {
			return errors.New("debt reconciliation conflicts with payment history")
		}
		totals[r.DebtID] += r.Before - r.After
		balances[r.DebtID], indexes[r.DebtID], last[r.DebtID] = r.After, idx, r.AsOf
	}
	return nil
}

// InstallmentStatements returns the latest confirmed progress per loan.
// Balance-only adjustments do not replace the last known schedule.
func (d Data) InstallmentStatements(cutoff string) map[string]*DebtReconciliation {
	latest := make(map[string]*DebtReconciliation)
	for i, row := range d.DebtReconciliations {
		if row.AsOf <= cutoff && row.NextDueDate != "" {
			latest[row.DebtID] = &d.DebtReconciliations[i]
		}
	}
	return latest
}

// A rollover fee is an external service cost, not a change to opening principal.
func (d Debt) AllowsPaymentDate(date, method, today string) bool {
	return validDate(date) && date <= today && (date >= d.CreatedAt || d.Kind == "card" && method == "rollover")
}

// Check new payments without invalidating old statements when terms change.
func (d Data) CheckPaymentChanges(previous Data, today string) error {
	// Preserve old receipts on unrelated syncs, but do not create future income or charge interest on a split bill.
	type receiptKey struct {
		loan, bill string
		receipt    LoanReceipt
	}
	var legacy map[receiptKey]bool
	for _, loan := range d.Receivables {
		for _, receipt := range loan.Receipts {
			if receipt.Date <= today && (loan.BillID == "" || receipt.Interest == 0) {
				continue
			}
			if legacy == nil {
				legacy = make(map[receiptKey]bool)
				for _, old := range previous.Receivables {
					for _, r := range old.Receipts {
						legacy[receiptKey{old.ID, old.BillID, r}] = true
					}
				}
			}
			if legacy[receiptKey{loan.ID, loan.BillID, receipt}] {
				continue
			}
			if receipt.Date > today {
				return errors.New("Ngày thu không được sau hôm nay. Nếu chưa nhận tiền, hãy đặt hạn thu.")
			}
			return errors.New("Khoản chia hóa đơn không tính lãi.")
		}
	}
	if len(d.Payments) == 0 {
		return nil
	}
	debts := make(map[string]*Debt, len(d.Debts))
	for i := range d.Debts {
		debts[d.Debts[i].ID] = &d.Debts[i]
	}
	var old map[string]*Payment
	var starts map[string]string
	statements := previous.InstallmentStatements(today)
	for _, p := range d.Payments {
		debt := debts[p.DebtID]
		if debt == nil {
			return errors.New("Không tìm thấy khoản nợ.")
		}
		badDate := !debt.AllowsPaymentDate(p.Date, p.CardMethod, today)
		statement := statements[p.DebtID]
		settled := statement != nil && p.BeforePeriod(statement.NextDueDate)
		if !settled && !badDate && !(debt.InterestFree && p.Interest > 0) {
			continue
		}
		if old == nil {
			starts = make(map[string]string, len(previous.Debts))
			for _, v := range previous.Debts {
				starts[v.ID] = v.CreatedAt
			}
			old = make(map[string]*Payment, len(previous.Payments))
			for i := range previous.Payments {
				old[previous.Payments[i].ID] = &previous.Payments[i]
			}
		}
		prior := old[p.ID]
		if prior != nil && (!settled || prior.Period == p.Period) && prior.DebtID == p.DebtID && prior.Date == p.Date && prior.Interest == p.Interest && prior.Principal == p.Principal && prior.Fee == p.Fee {
			if !badDate || starts[p.DebtID] == debt.CreatedAt {
				continue
			}
		}
		if settled {
			return errors.New("Kỳ này đã được đối soát. Nếu trả trước, hãy chọn kỳ chưa trả.")
		}
		if badDate {
			return errors.New("Ngày trả phải từ ngày bắt đầu khoản nợ đến hôm nay. Nếu chưa trả, hãy lập kế hoạch.")
		}
		return errors.New("Khoản nợ này không tính lãi. Hãy kiểm tra lại phần lãi và phí.")
	}
	return nil
}
