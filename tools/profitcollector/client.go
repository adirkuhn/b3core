package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// maxPush is how many quotes b3core takes in one push.
	maxPush = 2000
	// maxTickers is how many tickers the collector follows at once.
	maxTickers = 2000
	// maxFixed is how many it follows all the time: shares, legs and
	// monthly options.
	maxFixed = 1400
	// maxFocus is how many tickers of the shares in focus it follows: three
	// shares and their options.
	maxFocus = 403
	// maxAnswer bounds what the collector reads of an answer.
	maxAnswer = 1 << 20
)

var fieldPattern = regexp.MustCompile(`^[a-z_]{1,30}(\[[0-9]{1,4}\])?(\.[a-z_]{1,30})?$`)

// quoteField reads a field error of a push, such as quotes[3].bid.
var quoteField = regexp.MustCompile(` quotes\[([0-9]{1,4})\]\.([a-z_]{1,30}) ([A-Z][A-Z0-9_]{2,39})`)

var tickerPattern = regexp.MustCompile(`^([A-Z][A-Z0-9]{3}[0-9]{1,2}|[A-Z][A-Z0-9]{3}[A-X][0-9]{1,4}(W[0-9]|[A-Z])?)$`)

// ErrRefused means b3core refused the key or the push: running again will not
// help until the key or the collector changes.
var ErrRefused = errors.New("refused by b3core")

// WaitError means b3core asks to send again later.
type WaitError struct {
	Status int
	After  time.Duration
}

func (e *WaitError) Error() string {
	return fmt.Sprintf("b3core is busy (HTTP %d): again in %s", e.Status, e.After)
}

// Client talks to b3core with a key of the realtime kind.
type Client struct {
	base string
	key  string
	http *http.Client
}

// NewClient accepts only https, or http to this computer for a test, so that
// the key never travels in clear.
func NewClient(address, key string, h *http.Client) (*Client, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, errors.New("the address of b3core must be like https://b3core.example.com")
	}
	host := u.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return nil, errors.New("the address of b3core must use https")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || host == "" {
		return nil, errors.New("the address of b3core must be like https://b3core.example.com")
	}
	return &Client{base: u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), key: key, http: h}, nil
}

// Lists are what b3core lists to follow: Fixed all the time, Weekly in
// turns.
type Lists struct {
	Fixed, Weekly []string
}

// Tickers returns the shares and options to follow, in order. With chain it
// asks for the options around the money of each share too.
func (c *Client) Tickers(ctx context.Context, chain bool) (Lists, error) {
	var got struct {
		Tickers []string `json:"tickers"`
		Options []string `json:"options"`
		Weekly  []string `json:"weekly"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/realtime/tickers?chain="+strconv.FormatBool(chain), nil, &got); err != nil {
		return Lists{}, err
	}
	fixed := clean(append(got.Tickers, got.Options...), maxFixed)
	weekly := slices.DeleteFunc(clean(got.Weekly, maxTickers), func(t string) bool { return slices.Contains(fixed, t) })
	return Lists{Fixed: fixed, Weekly: weekly}, nil
}

// Focus returns the shares open in the pages of the user and their options,
// in order.
func (c *Client) Focus(ctx context.Context) ([]string, error) {
	var got struct {
		Shares  []string `json:"shares"`
		Options []string `json:"options"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/realtime/focus", nil, &got); err != nil {
		return nil, err
	}
	return clean(append(got.Shares, got.Options...), maxFocus), nil
}

// clean keeps, in order and once each, at most limit shares and options of
// B3: only they become topics of Profit, whatever the answer says.
func clean(tickers []string, limit int) []string {
	all := slices.DeleteFunc(slices.Clone(tickers), func(t string) bool { return !tickerPattern.MatchString(t) })
	slices.Sort(all)
	all = slices.Compact(all)
	return all[:min(len(all), limit)]
}

// Pushed is what b3core kept of a push.
type Pushed struct {
	Kept    int `json:"kept"`
	Ignored int `json:"ignored"`
}

// Push sends at most 2000 quotes.
func (c *Client) Push(ctx context.Context, quotes []Quote) (Pushed, error) {
	var got Pushed
	body := struct {
		Source string  `json:"source"`
		Quotes []Quote `json:"quotes"`
	}{"profit", quotes[:min(len(quotes), maxPush)]}
	err := c.do(ctx, http.MethodPost, "/api/v1/realtime/quotes", body, &got)
	// b3core names a refused quote by its place in the push: tell its ticker.
	if err != nil && errors.Is(err, ErrRefused) {
		if m := quoteField.FindStringSubmatch(err.Error()); m != nil {
			if i, _ := strconv.Atoi(m[1]); i < len(body.Quotes) {
				return got, fmt.Errorf("%w: %s %s %s", err, body.Quotes[i].Ticker, m[2], m[3])
			}
		}
	}
	return got, err
}

func (c *Client) do(ctx context.Context, method, path string, body, into any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// The error of the transport names the address, never the key.
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		return json.Unmarshal(answer, into)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable:
		return &WaitError{Status: resp.StatusCode, After: retryAfter(resp.Header.Get("Retry-After"))}
	default:
		// The problem names a code; nothing else of the answer is repeated.
		var problem struct {
			Code   string `json:"code"`
			Errors []struct {
				Field string `json:"field"`
				Code  string `json:"code"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(answer, &problem)
		code := ""
		if codePattern(problem.Code) {
			code = " " + problem.Code
		}
		// The first field error, when it is plain, tells what was refused.
		if len(problem.Errors) > 0 && fieldPattern.MatchString(problem.Errors[0].Field) && codePattern(problem.Errors[0].Code) {
			code += " " + problem.Errors[0].Field + " " + problem.Errors[0].Code
		}
		if resp.StatusCode >= 500 {
			return fmt.Errorf("%s %s: HTTP %d%s", method, path, resp.StatusCode, code)
		}
		return fmt.Errorf("%s %s: HTTP %d%s: %w", method, path, resp.StatusCode, code, ErrRefused)
	}
}

func codePattern(code string) bool {
	if code == "" || len(code) > 40 {
		return false
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && r != '_' {
			return false
		}
	}
	return true
}

// retryAfter reads seconds, a minute when b3core names none.
func retryAfter(header string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || seconds <= 0 {
		return time.Minute
	}
	return time.Duration(min(seconds, 600)) * time.Second
}
