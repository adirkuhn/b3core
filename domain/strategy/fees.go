package strategy

import "math"

// Fees are the rates of B3 for an individual, as shares of the value traded.
// Brokerage is left out: it depends on the broker.
type Fees struct {
	// Option is charged on the premium of each option bought or sold.
	Option float64
	// Stock is charged on the value of the shares traded, and on the strike
	// of an option exercised, which trades the shares at it.
	Stock float64
	// Box is charged on the premiums of a box of four legs instead of Option.
	// A box held to its expiry is exercised for free.
	Box float64
}

// Charges are the fees of one structure.
type Charges struct {
	fees Fees
	box  bool
}

// For returns the charges of a structure.
func (f Fees) For(structure Structure) Charges {
	return Charges{fees: f, box: structure == Box}
}

// Entry is what opening the position costs per unit.
func (c Charges) Entry(p Position) float64 {
	return c.trading(p, func(i int) float64 { return p[i].Price })
}

// Closing is what trading every leg back at these values costs per unit.
func (c Charges) Closing(p Position, values []float64) float64 {
	return c.trading(p, func(i int) float64 { return values[i] })
}

func (c Charges) trading(p Position, price func(leg int) float64) float64 {
	var total float64
	for i, l := range p {
		rate := c.fees.Option
		switch {
		case l.Instrument == Stock:
			rate = c.fees.Stock
		case c.box:
			rate = c.fees.Box
		}
		total += rate * price(i) * float64(l.Quantity)
	}
	return total
}

// At is what the position costs per unit if held to the expiry at a price:
// the entry and the exercise of every option in the money.
func (c Charges) At(p Position, spot float64) float64 {
	total := c.Entry(p)
	if c.box {
		return total
	}
	for _, l := range p {
		if l.Later != nil || !l.inTheMoney(spot) {
			continue
		}
		total += c.fees.Stock * l.Strike * float64(l.Quantity)
	}
	return total
}

// Around is the most At charges at a price or next to it on either side: at a
// strike the option may or may not be exercised.
func (c Charges) Around(p Position, spot float64) float64 {
	return max(c.At(p, math.Nextafter(spot, 0)), c.At(p, spot), c.At(p, math.Nextafter(spot, math.Inf(1))))
}

func (l Leg) inTheMoney(spot float64) bool {
	switch l.Instrument {
	case Call:
		return spot > l.Strike
	case Put:
		return spot < l.Strike
	}
	return false
}
