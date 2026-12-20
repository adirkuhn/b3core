# Redesign of the terminal

**Status: approved. Building; see Progress.**

## What is wrong

| Problem | Cause |
|---|---|
| The first page shows assets that almost nobody trades | The list is ordered by ticker, so it starts with A1AP34 |
| No page says how much a price moved | The API returns no daily change |
| Eleven links of equal weight at the top | Trading and administration share one menu |
| Ideas hide behind a button, and the options are below the edge of the screen | The asset page is one long column |
| Suggestions and Journal are empty pages | Nothing is calculated until somebody asks, one asset at a time |
| Terms such as "SMA20 beyond SMA50" explain nothing | The page prints the names of the internal checks |
| Much scrolling and little information | Spacing of a text page instead of a work tool |

## Proposal

- **One screen for the work.** Assets on the left, chart and options in the middle, ideas on the right. Choosing an asset changes everything at once.
- **Chart and strikes share one price axis.** Open interest stands beside the chart at the height of its strike, so it is visible where contracts gather around the price. This needs the PR file of [phase 6](phase-6.md).
- **Assets by turnover**, with price, daily change and a small chart. Other orders: gains, losses, cheapest volatility.
- **A sentence instead of indicator names:** "In a downtrend, between support at 38.73 and resistance at 44.87. Options are cheap compared with the last 96 sessions." The numbers stay under Details.
- **Ideas show a picture of the result**, the most you gain and lose in reais, and two buttons. They are calculated for the 30 most traded assets after each import, so the page Ideas is never empty without a reason.
- **Three places:** Market, Ideas, Journal. Administration moves to its own area with its own menu.
- **Keyboard:** `/` finds an asset.
- Colours, typeface, dark mode and contrast stay. They were checked for colour blindness.

## Contract

`GET /api/v1/assets` gets `sort` (`ticker`, `turnover`, `gain`, `loss`; `ticker` stays the default) and returns `change` and `closes`, the last 30 closing prices. The cursor belongs to its order, and a cursor of another order gets `400`. No other endpoint changes.

## Acceptance criteria

1. The first page opens the most traded share with chart, options and ideas, without another click.
2. At 1440 by 900 the chart, the ideas and the start of the options are visible without scrolling.
3. A user who is no platform admin sees no administration.
4. Everything works with the keyboard, at a width of 390, and in light and dark.

## Progress

- Built: the asset list contract, the workspace (list, chart with open interest per strike, options, ideas), the sentence, the menu with administration apart, and `/` search. Checked at 1440 by 900, at 390 wide, and in light and dark.
- Search ranks the ticker typed first. The API orders matches by ticker, so the page asks for 20 and ranks them.
- Left out: the order by cheapest volatility. The IV Rank is computed in Go when it is read, so sorting by it needs it stored at import.
- Next: ideas calculated for the 30 most traded assets after each import, so that criterion 1 holds without a click. Until then the ideas column has a button.
