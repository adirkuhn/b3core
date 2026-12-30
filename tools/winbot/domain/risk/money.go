package risk

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Money is an amount of reais in centavos. Money is never a float.
type Money int64

// Reais is a whole amount of reais.
func Reais(r int64) Money { return Money(r * 100) }

// Cents is an amount of centavos.
func Cents(c int64) Money { return Money(c) }

// String writes the amount as Brazilians do, as R$ 1.234,56.
func (m Money) String() string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	whole := strconv.FormatInt(int64(m)/100, 10)
	var groups []string
	for len(whole) > 3 {
		groups = append([]string{whole[len(whole)-3:]}, groups...)
		whole = whole[:len(whole)-3]
	}
	groups = append([]string{whole}, groups...)
	return fmt.Sprintf("%sR$ %s,%02d", sign, strings.Join(groups, "."), int64(m)%100)
}

// ParseMoney reads a positive amount of reais, such as 100, 250,50, 1.000,50 or
// 12.34.
func ParseMoney(s string) (Money, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "R$"))
	if s == "" {
		return 0, errors.New("empty amount")
	}
	whole, cents := s, ""
	if i := strings.LastIndexAny(s, ",."); i >= 0 && len(s)-i-1 <= 2 && (s[i] == ',' || !strings.Contains(s, ",")) {
		whole, cents = s[:i], s[i+1:]
	}
	whole = strings.ReplaceAll(whole, ".", "")
	if strings.ContainsAny(whole, ",") {
		return 0, fmt.Errorf("amount %q: use 1.234,56", s)
	}
	r, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || r < 0 {
		return 0, fmt.Errorf("amount %q: not a positive number", s)
	}
	for len(cents) < 2 {
		cents += "0"
	}
	c, err := strconv.ParseInt(cents, 10, 64)
	if err != nil || c < 0 {
		return 0, fmt.Errorf("amount %q: bad centavos", s)
	}
	return Reais(r) + Money(c), nil
}
