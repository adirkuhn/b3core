//go:build windows

// Command profitcollector sends to b3core the quotes of the shares and
// options you follow, read from the Profit Pro open on this computer through
// its RTD server. It never reads, asks for or sends your Profit login.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"
)

const usage = `usage:
  profitcollector.exe save-key
  profitcollector.exe run --url https://your-b3core-address [--chain=false] [--weekly-every 5m] [--verbose]`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "save-key":
		err = saveKey()
	case "run":
		err = run(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "profitcollector:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	address := flags.String("url", "", "address of b3core, such as https://b3core.example.com")
	chain := flags.Bool("chain", true, "follow the options around the money of each share of the watchlist")
	weeklyEvery := flags.Duration("weekly-every", DefaultWeeklyEvery, "the round of the weekly options, from 1m to 15m")
	verbose := flags.Bool("verbose", false, "tell each push")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *weeklyEvery < MinWeeklyEvery || *weeklyEvery > MaxWeeklyEvery {
		return fmt.Errorf("--weekly-every must be from %s to %s", MinWeeklyEvery, MaxWeeklyEvery)
	}
	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	key, err := storedKey()
	if err != nil {
		return err
	}
	client, err := NewClient(*address, key, &http.Client{Timeout: 20 * time.Second})
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	book := NewBook()
	for ctx.Err() == nil {
		feed, err := openFeed()
		if err != nil {
			log.Warn("Profit is not ready, trying again in a minute", "error", err)
			wait(ctx, time.Minute)
			continue
		}
		log.Info("connected to Profit")
		r := &Runner{Feed: feed, Client: client, Book: book, Chain: *chain, Log: log, WeeklyEvery: *weeklyEvery}
		err = r.Run(ctx)
		switch {
		case errors.Is(err, ErrRefused):
			return err
		case errors.Is(err, ErrClosed):
			log.Warn("Profit closed, trying again in a minute")
			book = NewBook() // its values are no longer current
			wait(ctx, time.Minute)
		}
	}
	return nil
}

func wait(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
