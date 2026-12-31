package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/swing"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// SwingRepository implements swing.Readings.
type SwingRepository struct{}

var _ swing.Readings = SwingRepository{}

// Traded returns the shares, funds and receipts with prices of the session.
func (SwingRepository) Traded(ctx context.Context, date time.Time) ([]string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tickers []string
	err = tx.Raw(`SELECT b.ticker FROM daily_bars b JOIN assets a USING (ticker)
		WHERE b.date = ? AND a.kind <> 'index' ORDER BY b.ticker`, date).Scan(&tickers).Error
	return tickers, err
}

// swingIdeaRow is an idea as JSON.
type swingIdeaRow struct {
	Setup      string         `json:"setup"`
	Direction  string         `json:"direction"`
	Date       time.Time      `json:"date"`
	ValidUntil time.Time      `json:"valid_until"`
	Entry      float64        `json:"entry"`
	Stop       float64        `json:"stop"`
	Target     float64        `json:"target"`
	Projected  bool           `json:"projected"`
	Rate       *float64       `json:"rate,omitempty"`
	Average    *float64       `json:"average,omitempty"`
	Cases      int            `json:"cases"`
	OwnCases   int            `json:"own_cases"`
	OwnWins    int            `json:"own_wins"`
	ToTarget   int            `json:"to_target"`
	Signs      []swingSignRow `json:"signs"`
}

type swingSignRow struct {
	Name   string  `json:"name"`
	Agrees bool    `json:"agrees"`
	Value  float64 `json:"value"`
	Limit  float64 `json:"limit"`
}

type swingMissingRow struct {
	Cause     string   `json:"cause"`
	Setup     string   `json:"setup,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Average   *float64 `json:"average,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Trigger   *float64 `json:"trigger,omitempty"`
}

func newSwingIdeaRow(i swing.Idea) swingIdeaRow {
	r := swingIdeaRow{Setup: string(i.Setup), Direction: string(i.Direction), Date: i.Date, ValidUntil: i.ValidUntil, Entry: i.Entry, Stop: i.Stop,
		Target: i.Target, Projected: i.Projected, Rate: i.Odds.Rate, Average: i.Odds.Average, Cases: i.Odds.Cases, OwnCases: i.Odds.OwnCases,
		OwnWins: i.Odds.OwnWins, ToTarget: i.Odds.ToTarget, Signs: []swingSignRow{}}
	for _, s := range i.Signs {
		r.Signs = append(r.Signs, swingSignRow{string(s.Name), s.Agrees, s.Value, s.Limit})
	}
	return r
}

func (r swingIdeaRow) toDomain() swing.Idea {
	i := swing.Idea{Plan: swing.Plan{Setup: swing.Setup(r.Setup), Direction: chart.Direction(r.Direction), Date: r.Date, Entry: r.Entry, Stop: r.Stop,
		Target: r.Target, Projected: r.Projected}, ValidUntil: r.ValidUntil,
		Odds: swing.Odds{Rate: r.Rate, Average: r.Average, Cases: r.Cases, OwnCases: r.OwnCases, OwnWins: r.OwnWins, ToTarget: r.ToTarget}}
	for _, s := range r.Signs {
		i.Signs = append(i.Signs, swing.Sign{Name: swing.SignName(s.Name), Agrees: s.Agrees, Value: s.Value, Limit: s.Limit})
	}
	return i
}

// swingReadingRow is a reading as the insert reads it.
type swingReadingRow struct {
	Ticker  string           `json:"ticker"`
	Close   float64          `json:"close"`
	Ideas   []swingIdeaRow   `json:"ideas"`
	Missing *swingMissingRow `json:"missing"`
}

// Replace implements swing.Readings.
func (SwingRepository) Replace(ctx context.Context, session time.Time, readings []swing.Reading) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	rows := make([]swingReadingRow, len(readings))
	for i, r := range readings {
		rows[i] = swingReadingRow{Ticker: r.Ticker, Close: r.Close, Ideas: []swingIdeaRow{}}
		for _, idea := range r.Ideas {
			rows[i].Ideas = append(rows[i].Ideas, newSwingIdeaRow(idea))
		}
		if m := r.Missing; m != nil {
			rows[i].Missing = &swingMissingRow{string(m.Cause), string(m.Setup), string(m.Direction), m.Average, string(m.Reason), m.Trigger}
		}
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return false, err
	}
	var later bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM swing_readings WHERE session > ?)`, session).Scan(&later).Error; err != nil || later {
		return false, err
	}
	if err := tx.Exec(`DELETE FROM swing_readings`).Error; err != nil {
		return false, fmt.Errorf("remove the earlier readings: %w", err)
	}
	err = tx.Exec(`INSERT INTO swing_readings (ticker, session, close, ideas, missing)
		SELECT ticker, ?::date, close, ideas, missing
		FROM json_to_recordset(?::json) AS r(ticker text, close double precision, ideas jsonb, missing jsonb)`, session, string(encoded)).Error
	if err != nil {
		return false, fmt.Errorf("save readings: %w", err)
	}
	return true, nil
}

// List implements swing.Readings.
func (SwingRepository) List(ctx context.Context, tickers []string, top int) ([]swing.Listed, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker    string
		Session   time.Time
		Close     float64
		Ideas     string
		Missing   *string
		Name      string
		Liquidity float64
		Top       bool
	}
	err = tx.Raw(`WITH ranked AS (
			SELECT r.ticker, r.session, r.close, r.ideas, r.missing, a.name, a.kind, coalesce(l.value, 0) AS liquidity,
				a.kind = 'stock' AND rank() OVER (PARTITION BY a.kind ORDER BY coalesce(l.value, 0) DESC, r.ticker) <= ? AS top
			FROM swing_readings r
			JOIN assets a USING (ticker)
			CROSS JOIN LATERAL (SELECT avg(volume) AS value FROM (
				SELECT volume FROM daily_bars b WHERE b.ticker = r.ticker AND b.date <= r.session ORDER BY date DESC LIMIT ?) v) l)
		SELECT ticker, session, close, ideas::text AS ideas, missing::text AS missing, name, liquidity, top FROM ranked
		WHERE top OR ticker IN (SELECT json_array_elements_text(?::json))
		ORDER BY ticker`, top, listedSessions, *tickerList(append([]string{}, tickers...))).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list readings: %w", err)
	}
	out := make([]swing.Listed, len(rows))
	for i, r := range rows {
		out[i] = swing.Listed{Reading: swing.Reading{Ticker: r.Ticker, Session: r.Session, Close: r.Close},
			Share: swing.Share{Name: r.Name, Liquidity: r.Liquidity, Top: r.Top}}
		var ideas []swingIdeaRow
		if err := json.Unmarshal([]byte(r.Ideas), &ideas); err != nil {
			return nil, fmt.Errorf("read ideas of %s: %w", r.Ticker, err)
		}
		for _, idea := range ideas {
			out[i].Ideas = append(out[i].Ideas, idea.toDomain())
		}
		if r.Missing != nil {
			var m swingMissingRow
			if err := json.Unmarshal([]byte(*r.Missing), &m); err != nil {
				return nil, fmt.Errorf("read the cause of %s: %w", r.Ticker, err)
			}
			out[i].Missing = &swing.Missing{Cause: swing.Cause(m.Cause), Setup: swing.Setup(m.Setup), Direction: chart.Direction(m.Direction),
				Average: m.Average, Reason: chart.Reason(m.Reason), Trigger: m.Trigger}
		}
	}
	return out, nil
}
