package finance

import (
	"math/big"
	"regexp"
	"strings"
)

const CurrencyCodes = "USD|EUR|GBP|JPY|CNY|KRW|AUD|CAD|SGD|THB|HKD|TWD|CHF|MYR|INR|PHP|IDR|NZD|AED|SAR|MXN|BRL|RUB|SEK|NOK|DKK|KWD|BHD|QAR|PLN|ZAR|TRY|HUF|CZK|VUV|LAK|KHR|MMK|BDT"
const AssetCodes = "BTC|ETH|USDT|USDC|SOL|BNB|XRP|DOGE"

var currency = regexp.MustCompile("^(" + CurrencyCodes + ")$")
var asset = regexp.MustCompile("^(" + AssetCodes + ")$")
var decimal = regexp.MustCompile(`^(0|[1-9][0-9]{0,14})(?:\.([0-9]{1,18}))?$`)

func ValidOriginal(code, value string) bool {
	m := decimal.FindStringSubmatch(value)
	if m == nil || strings.Trim(value, "0.") == "" {
		return false
	}
	if asset.MatchString(code) {
		return true
	}
	if !currency.MatchString(code) {
		return false
	}
	places := 2
	switch code {
	case "KRW", "JPY", "VUV":
		places = 0
	case "KWD", "BHD":
		places = 3
	}
	return len(m[2]) <= places
}

// Original units are evidence, not another posting. Never include them in VND totals.
func (t Transaction) OriginalLabel() string {
	if !ValidOriginal(t.OriginalCurrency, t.OriginalAmount) {
		return ""
	}
	units, _ := new(big.Rat).SetString(t.OriginalAmount)
	rate := new(big.Rat).Quo(big.NewRat(int64(t.Amount), 1), units)
	return strings.Replace(t.OriginalAmount, ".", ",", 1) + " " + t.OriginalCurrency + " · Thực tế ≈ " + strings.Replace(rate.FloatString(2), ".", ",", 1) + " ₫/" + t.OriginalCurrency
}

// Use the caller's decimal quote; round only the final VND total.
func ValueVND(code, units, quote string) (int64, bool) {
	if !ValidOriginal(code, units) || !decimal.MatchString(quote) {
		return 0, false
	}
	qty, _ := new(big.Rat).SetString(units)
	price, _ := new(big.Rat).SetString(quote)
	if price.Sign() <= 0 {
		return 0, false
	}
	value, _ := new(big.Int).SetString(qty.Mul(qty, price).FloatString(0), 10)
	return value.Int64(), value.IsInt64() && value.Int64() <= 9_000_000_000_000_000
}
