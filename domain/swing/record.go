package swing

import "github.com/adirkuhn/b3core/domain/chart"

const (
	// MinCases is the fewest cases that tell a rate.
	MinCases = 30
	// lean is how many cases of the other shares weigh on those of one.
	lean = 20
	// farReward splits the plans by reward: a farther target is reached less.
	farReward = 2.25
)

// Key joins the plans that are counted together.
type Key struct {
	Setup     Setup
	Direction chart.Direction
	// Far tells a target from 2.25 risks on.
	Far bool
}

// KeyOf returns the key of a plan.
func KeyOf(p Plan) Key { return Key{p.Setup, p.Direction, p.RewardRisk() >= farReward} }

// Tally counts closed trades.
type Tally struct {
	Cases int
	// Wins reached the target before the stop and in time.
	Wins int
	// Gain is the sum of the results, in risks, after costs.
	Gain float64
	// Sessions is the sum of those that the wins took.
	Sessions int
}

func (t Tally) plus(o Tally) Tally {
	return Tally{t.Cases + o.Cases, t.Wins + o.Wins, t.Gain + o.Gain, t.Sessions + o.Sessions}
}

// Record is what each kind of plan did in the past.
type Record map[Key]Tally

// Add joins another record to r.
func (r Record) Add(other Record) {
	for k, t := range other {
		r[k] = r[k].plus(t)
	}
}

// Odds is how often plans like one worked. It is the past, no forecast.
type Odds struct {
	// Rate is the share that reached the target, nil with fewer than MinCases.
	Rate *float64
	// Average is the average result in risks, nil when Rate is.
	Average *float64
	// Cases are those of all shares, and OwnCases those of the share.
	Cases, OwnCases, OwnWins int
	// ToTarget is the average sessions of a win, 0 without any.
	ToTarget int
}

// Odds joins the cases of all shares with those of one, which weigh more the
// more there are.
func (r Record) Odds(k Key, own Tally) Odds {
	all := r[k]
	o := Odds{Cases: all.Cases, OwnCases: own.Cases, OwnWins: own.Wins}
	if all.Wins > 0 {
		o.ToTarget = (all.Sessions + all.Wins/2) / all.Wins
	}
	if all.Cases < MinCases {
		return o
	}
	blend := func(total, mine float64) *float64 {
		return new((mine + lean*total/float64(all.Cases)) / float64(own.Cases+lean))
	}
	o.Rate, o.Average = blend(float64(all.Wins), float64(own.Wins)), blend(all.Gain, own.Gain)
	return o
}

// Losing tells plans that lost money on average.
func (o Odds) Losing() bool { return o.Average != nil && *o.Average <= 0 }

// Cases counts the trades of the record.
func (r Record) Cases() int {
	n := 0
	for _, t := range r {
		n += t.Cases
	}
	return n
}
