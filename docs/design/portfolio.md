# Portfolio consolidator

A user imports the XLSX files that the investor area of B3 exports. The portfolio is consolidated from them.

- **Negociação** (`trades`): the purchases and sales of the cash and odd-lot markets. A ticker ending in F is read without the F. Options, futures and other markets are left out.
- **Movimentação** (`movements`): dividends, interest on equity, income, splits ("desdobro"), reverse splits ("grupamento") and bonus shares ("bonificação em ativos"). Settlements repeat the trades and are left out. Other events are listed as not applied.

The file is not kept. Each movement gets a key from its content and its count among equal movements of the same file, so overlapping files add only what is new, while two equal purchases on one day stay two. The same file twice answers 409 `ALREADY_IMPORTED`. Deleting an import removes the movements it added.

## Average price

Movements are applied in date order, and on one day those that bring shares in go first. The rule is that of the Receita:

- Purchases add their value to the cost.
- Bonus shares add the cost per share that the company stated.
- Sales keep the average, and their result against it is realised.
- Splits and reverse splits change only the number of shares.

Fees are not in the files and are left out. Selling more than the files show bought marks the holding as incomplete, because an earlier file is missing.

## Limits

- 4 MiB per file. Each part of the workbook may expand to at most 64 MiB, with at most 20,000 rows, 64 columns and 200,000 shared strings.
- 10 imports a minute and 200 imports per user.

## Data

`portfolio_imports` and `portfolio_movements` are tenant tables with forced RLS. Amounts are in ten-thousandths of a real. The events are `portfolio.import.completed` and `portfolio.import.deleted`. They carry counts, never the file name or the movements.

## Not built

Subscription rights, mergers and ticker changes, fees from brokerage notes, and the monthly tax on sales.
