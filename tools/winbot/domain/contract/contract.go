// Package contract names the mini index future being traded. Its contracts
// expire in the even months, on the Wednesday nearest the 15th.
package contract

import (
	"fmt"
	"time"
)

// Root is the code of the mini index future.
const Root = "WIN"

var letters = map[time.Month]string{
	time.February: "G", time.April: "J", time.June: "M",
	time.August: "Q", time.October: "V", time.December: "Z",
}

// Expiry is the day a contract of an even month expires, at noon UTC. A
// holiday that moves it is not known here: set the symbol by hand then.
func Expiry(year int, month time.Month) time.Time {
	fifteenth := time.Date(year, month, 15, 12, 0, 0, 0, time.UTC)
	shift := int(time.Wednesday) - int(fifteenth.Weekday())
	if shift > 3 {
		shift -= 7
	} else if shift < -3 {
		shift += 7
	}
	return fifteenth.AddDate(0, 0, shift)
}

// Current is the symbol to trade on a day: the next contract to expire, or the
// one after it from rollDays before its expiry.
func Current(on time.Time, rollDays int) string {
	year, month := on.Year(), on.Month()
	if month%2 == 1 {
		month++
	}
	for {
		if month > time.December {
			year, month = year+1, time.February
		}
		roll := Expiry(year, month).AddDate(0, 0, -rollDays)
		if on.Before(time.Date(roll.Year(), roll.Month(), roll.Day(), 0, 0, 0, 0, on.Location())) {
			return fmt.Sprintf("%s%s%02d", Root, letters[month], year%100)
		}
		month += 2
	}
}
