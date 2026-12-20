// Package clock tells the time.
package clock

import "time"

// System implements application.Clock with the time of the machine.
type System struct{}

// Now returns the current time.
func (System) Now() time.Time { return time.Now() }
