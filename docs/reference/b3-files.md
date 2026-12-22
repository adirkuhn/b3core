# B3 files

Every free file that B3 publishes per session, what it contains and how to read it. Checked on 2026-12-20 with the files of the session 2026-12-18, the [list of files](https://www.b3.com.br/pt_br/market-data-e-indices/servicos-de-dados/market-data/historico/boletins-diarios/pesquisa-por-pregao/pesquisa-por-pregao/) and the [official layouts](https://www.b3.com.br/pt_br/market-data-e-indices/servicos-de-dados/market-data/historico/boletins-diarios/pesquisa-por-pregao/layout-dos-arquivos/) of B3. Where a layout was not found, this page says so.

COTAHIST, PE and PR are imported today. The plan for the others is in [phase 6](../design/phase-6.md).

## How to download

| Source | Address |
|---|---|
| Session files | `https://www.b3.com.br/pesquisapregao/download?filelist=<code><yymmdd>.<ending>` |
| Price history | `https://bvmf.bmfbovespa.com.br/InstDados/SerHist/COTAHIST_<period>.ZIP` |
| Risk scenarios | `https://download.bmfbovespa.com.br/FTP/IPNv2/RISCO/<name><yymmdd>.zip` |

Rules for session files:

- **A missing file is not a 404.** The answer is 200 with an empty archive of 22 bytes. A slow answer is also possible, so a timeout does not mean that a file is missing.
- **Archives are nested.** The answer is a ZIP with one file inside, which is itself a ZIP.
- **`.ex_` is a Windows program that unpacks itself.** Never run it. It opens as a normal ZIP.
- **An archive can hold several versions of a file.** Order them by the time in the archive, not by name: in `IN261218`, the version of 18:42 sorts before the version of 00:20.
- **The newest version can be shorter.** The last of the four versions of `PR261218` lacks 12,847 instruments of the third, among them options that expired that day, and 4,388 of these were traded. Read all versions of PR in order and let the newest value of each instrument win.
- **Encodings differ:** XML and the risk files are UTF-8, fixed-width files are Latin-1.
- Files with the ending `.txt` have either separators (`;`) or fixed widths. Positions below count from 1 and include the last one.

## Overview

"Since" is the oldest of four tested sessions (Dec 18 of 2018, 2020, 2023 and 2026) that has the file. Older ones may exist. Size is the download of one session, records are those of one version. The time is about when B3 updated the file, in São Paulo.

### Prices and instruments

| Code | Content | Format | Size | Records | Time | Since |
|---|---|---|---|---|---|---|
| [COTAHIST](#cotahist) | Daily prices of equities and options | Fixed width | 0.5 MB | 14,000 | 20:30 | 1986, per year |
| [PR](#pr) | Price report of all markets, with open interest and best offers | XML | 10.9 MB | 60,281 in all versions | 18:45 to 20:30 | 2018 |
| [SPRE](#spre-and-sprd) | Short price report, equities | XML | 1.3 MB | 48,284 | 20:00 | 2023 |
| [SPRD](#spre-and-sprd) | Short price report, derivatives | XML | 0.1 MB | 2,245 | 20:30 | 2023 |
| [IN](#in) | Registry of all instruments | XML | 21.0 MB | 124,745 | 00:20 and 18:45 | 2018 |
| [II](#ii) | Registry of indicators | XML | 0.1 MB | 2,795 | 00:20 and 18:45 | 2018 |
| [SecurityList](#securitylist) | Instruments that can be traded | CSV, JSON | 10.9 MB | 120,154 | 05:00 same day | 2026 |
| [IR](#ir) | Indices, fund values and references of BDRs | XML | 25 kB | 1,226 | 18:30 | 2018 |

### Options, rates and reference prices

| Code | Content | Format | Size | Records | Time | Since |
|---|---|---|---|---|---|---|
| [PE](#pe) | Reference premium and volatility of equity options | `;` | 1.0 MB | 66,402 | 19:30 | 2018 |
| [RE](#re) | Reference premium of derivative options | Fixed width | 0.2 MB | 8,164 | 20:30 | 2018 |
| [TS](#ts) | Interest and currency curves | Fixed width | 0.3 MB | 30,153 | 19:45 | 2018 |
| [ID](#id) | Economic and agricultural indicators | Fixed width | 0.1 MB | 5,260 | 19:00 | 2018 |
| [PU](#pu) | Reference prices of government bonds | `;` | 70 kB | 218 | 19:15 | 2018 |
| [RF](#rf) | Reference prices of fixed income funds | `;` | 68 kB | 83 | 20:00 | 2018 |
| [CT](#ct) | Dollar rates and settled trades | Fixed width | 348 B | 3 | 18:00 | 2018 |
| [CV](#cv) | Net volume of settled currency | Fixed width | 291 B | 3 | 18:00 | not tested |
| [MM](#mm) | Market value of currency swaps | Fixed width | 68 kB | 5 | 17:00 | 2018 |

### Risk and margin

| Code | Content | Format | Size | Records | Time | Since |
|---|---|---|---|---|---|---|
| [MT](#mt) | Highest theoretical margin per instrument | `;` | 3.6 MB | 738,000 lines | 06:00 next day | 2018 |
| [LD](#ld-and-la) | Daily liquidity limits | `;` | 0.7 MB | 100,698 | 08:40 next day | 2018 |
| [LA](#ld-and-la) | Other liquidity limits | `;` | 50 kB | 8,716 | 08:40 next day | not tested |
| [FP](#fp) | Primitive risk factors | `;` | 40 kB | 3,704 | 08:40 next day | 2020 |
| [FR](#fr) | Risk formulas | `;` | 1 kB | 79 | 08:40 next day | not tested |
| [AI](#ai) | Groups of standardized instruments | `;` | 0.4 MB | 100,261 | 08:40 next day | 2018 |
| [PG](#pg) | Parameters of the groups | `;` | 27 kB | 8,103 | 08:40 next day | not tested |
| [MP](#mp-and-mo) | Risk factors of standardized groups | `;` | 51 kB | 10,830 | 08:40 next day | not tested |
| [MO](#mp-and-mo) | Risk factors of over-the-counter groups | `;` | 15 kB | 4,251 | 08:40 next day | not tested |
| [CN](#cn) | Margin scenarios of liquid assets | `;` | 0.8 MB | 136,599 | 08:40 next day | not tested |
| [Scenarios](#risk-scenarios) | Full risk scenarios | `;` | up to 24 GB | not counted | 08:40 next day | not tested |

### Fees

| Code | Content | Format | Size | Records | Time | Since |
|---|---|---|---|---|---|---|
| [TX](#tx-va-un-and-di) | Fees of the equities market | XML | 1 kB | not counted | First day of the month | not tested |
| [VA](#tx-va-un-and-di) | Variables of the fee formulas | XML | 3 kB | not counted | First day of the month | not tested |
| [UN](#tx-va-un-and-di) | Fee per contract | XML | no answer | not counted | First day of the month | not tested |
| [DI](#tx-va-un-and-di) | Fee per contract, where it changes daily | XML | 0.1 MB | 34,929 | 07:30 | not tested |

### No longer published

| Code | Content | Last update |
|---|---|---|
| BE | Over-the-counter swaps and flexible options (`Eletro.txt`) | 2025-12-12 |
| PT | Locked positions (`PosTrav.txt`) | 2025-12-15 |
| IC, IV, IS | ISIN codes of rural notes, derivatives and swaps | 2025-12-12 |
| RV | Structured volatility trades. The product ended on 2023-08-14 | 2022-03-22 on the list |
| HF | Fees of high-frequency traders | 2022-04-01 |
| LB | Trades of Central Bank auctions | 2018-08-02 |
| GL | Weights of GTSLiNe | 2026-02-06 on the list, but the file is empty |

## Prices and instruments

### COTAHIST

`COTAHIST_D<ddmmyyyy>.ZIP` per session and `COTAHIST_A<yyyy>.ZIP` per year. Open, high, low, average and close, best bid and ask, trades, quantity, volume, strike and expiry. Prices are not adjusted for dividends or splits. The trailer counts the records; files until 18 December 2025, and those sampled from January to April 2026, count the header and the trailer too. The header can name the day after the session, so the day comes from the records. Options that closed under 0.0001 real per share are left out, and when an asset is listed twice, the second time with its ex-rights mark, the last row counts. Imported by the job `daily_prices`, and by `yearly_prices` from the annual files for the years before the previous one. The daily files are online from 2015; the annual ones from 1986, sorted by day. Until early 1998 assets have codes like `PET 2`, which the annual import leaves out, as it does the few index options of 1999 without a strike. See [phase 3](../design/phase-3.md).

### PR

`BVBG.086.01 PriceReport`. The most complete price file: equities, options, futures, loans and more. The tested archive holds four versions from 18:41 to 20:29, which have to be merged as described above. Each `PricRpt` is one instrument. Fields in `FinInstrmAttrbts` are missing when they do not apply.

| Field | Meaning | Example |
|---|---|---|
| `TradDt/Dt` | Session | 2026-12-18 |
| `SctyId/TckrSymb` | Ticker | PETRC300 |
| `FinInstrmId/OthrId/Id` | Number of the instrument at B3 | 200002007144 |
| `TradDtls/TradQty` | Trades | 4 |
| `TradDtls/DaysToSttlm` | Days to settlement, for forwards | 88 |
| `OpnIntrst` | **Open interest** | 61200 |
| `BestBidPric`, `BestAskPric` | **Best offers at the close** | 0.12, 0.63 |
| `FrstPric`, `MinPric`, `MaxPric`, `TradAvrgPric`, `LastPric` | Open, low, high, average, close | 17 |
| `FinInstrmQty` | Units traded | 400 |
| `NtlFinVol`, `IntlFinVol` | Volume in BRL and USD | 6800, 1201.34 |
| `RglrTxsQty`, `RglrTraddCtrcts`, `NtlRglrVol`, `IntlRglrVol` | Trades, units and volume of the regular market | 4, 400, 6800, 1201.34 |
| `NonRglrTxsQty`, `NonRglrTraddCtrcts`, `NtlNonRglrVol`, `IntlNonRglrVol` | The same outside the regular market | 11, 1700, 94043, 16614.49 |
| `OscnPctg` | Change in percent | 4.74 |
| `AdjstdQt`, `PrvsAdjstdQt` | **Settlement price** of a future, today and before | 308.25, 296 |
| `AdjstdQtTax`, `PrvsAdjstdQtTax` | Settlement as a rate | 7.39, 7.48 |
| `AdjstdQtStin`, `PrvsAdjstdQtStin` | State of the settlement price, such as `F` | F |
| `VartnPts`, `AdjstdValCtrct`, `EqvtVal` | Change in points, settlement value per contract, equivalent value | 12.25, 6933.8675, 1744.78 |
| `MinTradLmt`, `MaxTradLmt` | Price limits | 279.45, 312.55 |

### SPRE and SPRD

`BVBG.186.01` and `BVBG.187.01`. Parts of PR that are published earlier. SPRE has the prices and number of trades of equities and options. SPRD has prices, settlement and open interest of derivatives. They have no field that PR lacks.

### IN

`BVBG.028.02 InstrumentsFile`. One record per instrument, 443 MB unpacked, so it must be read as a stream. The common part has `Asst` (asset), `AsstDesc`, `Sgmt`, `Mkt` and `Desc`. The rest depends on the kind:

| Element | Kind | Main fields |
|---|---|---|
| `EqtyInf` | Shares, funds, BDRs | `TckrSymb`, `ISIN`, `CrpnNm` (company), `SpcfctnCd` (class), `AllcnRndLot` (lot size), `MktCptlstn` (shares issued), `DstrbtnId`, `CorpActnStartDt`, `GovnInd` (listing segment) |
| `OptnOnEqtsInf` | Equity options | `TckrSymb`, `ExrcPric` (strike), `OptnStyle` (`AMER`, `EURO`), `OptnTp` (`CALL`, `PUTT`), `XprtnDt`, `TradgStartDt`, `UndrlygInstrmId`, `AutomtcExrcInd` (automatic exercise) |
| `FutrCtrctsInf` | Futures | `TckrSymb`, `XprtnDt`, `XprtnCd`, `CtrctMltplr`, `AsstQtnQty`, `TradgEndDt`, `WrkgDays`, `ClnrDays` |
| `OptnOnSpotAndFutrsInf` | Options on futures and spot | Fields of options and of futures |
| `ExrcEqtsInf`, `DrvsOptnExrcInf` | Instruments for exercise | `TckrSymb`, `ISIN` |
| `EqtyFwdInf`, `BTCInf`, `StrtgyInf` | Forwards, loans, strategies | `TckrSymb`, legs of a strategy |
| `NtlBdInf`, `IntlBdInf`, `FxdIncmInf`, `FxdIncmNonTrdblInf` | Bonds | `ISIN`, `SelicCd`, `IsseDt`, `MtrtyDt` |
| `CshInf`, `FICInf`, `ADRInf`, `OTCInf` | Cash, funds, ADRs, over the counter | Codes and names |

`UndrlygInstrmId` is the number of the underlying, not its ticker. Find the ticker through `FinInstrmId/OthrId/Id` in the same file.

### II

`BVBG.029.02`. Names the indicators that other files use: `InstrmId/OthrId/Id`, `InstrmInf/Desc` and `Asst`, and in `EcncIndsInf` the type, the base of 252 or 360 days and the number of decimals (`DcmlPrcsn`).

### SecurityList

The same data as CSV, with 71 columns, and as JSON, with the names of the FIX protocol: `Symbol`, `SecurityID`, `StrikePrice`, `ExerciseStyle`, `MaturityDate`, `MinPriceIncrement` (tick), `MinOrderQty`, `MaxOrderQty`, `ISINNumber`. Only what is new compared with IN is useful: tick and order sizes. The tested files of 2018, 2020 and 2023 do not exist.

### IR

`BVBG.087.01 IndexReport`, one record with three lists:

- `IndxInf`: 43 indices. Open, low, high, average, close, previous close, `OscnVal` (change as a fraction), `SttlmVal` (settlement value) and the number of rising, falling and unchanged shares (`RsngShrsNb`, `FlngShrsNb`, `StblShrsNb`).
- `IOPVInf`: 68 indicative values of exchange traded funds.
- `BDRInf`: 1,115 reference prices of BDRs (`RefPric`).

## Options, rates and reference prices

### PE

Header line: the date. Then one line per option, traded or not:

`PETRM414;V;E;20270115;38.48;0.39;30.7363511622`

| # | Field | Notes |
|---|---|---|
| 1 | Ticker | |
| 2 | Kind | `C` call, `V` put |
| 3 | Style | `A` American, `E` European |
| 4 | Expiry | `yyyymmdd` |
| 5 | Strike | Decimal point |
| 6 | Reference premium | Decimal point |
| 7 | Volatility for this strike | Percent per year |

Compared with our own numbers for 2026-12-18: all 12,669 options in both sources have the same style. B3 gives a volatility for 66,402 options and we compute one for 8,572. For the 2,696 options with a volume above R$10,000 the median difference is 2.3 points, and one in ten differs by more than 16.5 points. A likely cause is that we use the last trade, which can be hours older than the closing price of the share.

### RE

`Premio.txt`, 68 characters per line.

| Position | Field | Notes |
|---|---|---|
| 1-6 | Sequence | |
| 7-9, 10-11 | Fixed values | `001`, `01` |
| 12-19 | Session | `yyyymmdd` |
| 20-22 | Commodity | `DOL` |
| 23 | Market | `3` on spot, `4` on futures |
| 24-27 | Series | |
| 28 | Kind | `C` call, `V` put |
| 29 | Style | `A`, `E` |
| 30-37 | Expiry | `yyyymmdd` |
| 38-52 | Strike | Decimals as given in 68. `000000008500000` with 3 is 8500 |
| 53-67 | Reference premium | Decimals as given in 68 |
| 68 | Number of decimals | The layout names no field. Dollar strikes are only plausible when it applies to the strike too |

### TS

`TaxaSwap.txt`, 72 characters per line. More than 60 curves, such as `PRE` (DI against fixed rate), `DOL` and `DIC` (DI against inflation). `PRE` gives the risk-free rate for each expiry.

| Position | Field | Notes |
|---|---|---|
| 1-6 | Sequence | |
| 7-9, 10-11 | Fixed values | `001`, `01` |
| 12-19 | Session | `yyyymmdd` |
| 20-21 | Code of the term structures | `T1` |
| 22-26 | Curve | `PRE` |
| 27-41 | Description | `DIxPRE` |
| 42-46 | Calendar days | |
| 47-51 | Business days | |
| 52 | Sign | `+`, `-` |
| 53-66 | Rate | 7 decimals |
| 67 | Vertex | `F` fixed, `M` moving |
| 68-72 | Code of the vertex | |

Example: `0000300001+00000136500000F00001` is 13.65 for 3 calendar days and 1 business day.

### ID

`Indic.txt`, 109 characters per line: prices and rates that B3 uses in settlements.

| Position | Field | Notes |
|---|---|---|
| 1-6, 7-9, 10-11 | Sequence and fixed values | |
| 12-19 | Date of the value | `yyyymmdd`. One file can hold the previous day too |
| 20-21 | Group | `IA` agricultural, `DE` foreign debt, `RT` general, `BV` Ibovespa, `ME` currencies, `ID` IDI index. The files also use groups that the layout does not list, such as `BB` |
| 22-46 | Indicator | |
| 47-71 | Value, with sign | Decimals as given in 72-73 |
| 72-73 | Number of decimals | |

### PU

`PUWEB.txt`. Header `01;<date>;PUWEB.TXT`, then:

`02;100000;LTN;20240118;20270101;995.44560000;995.44560000;995.44560000`

Type, code, bond, issue date, maturity, price, price in the stress scenario, price for the next day.

### RF

No layout was found. Header line: the date. Example: `03BKETF11;20500815;5924;8641;53.39;1.0;1.0;1.0`. From the values: ticker, maturity, business days, calendar days and price. The meaning of the last three numbers is unknown.

### CT

`CT<yymmdd>`, 139 characters per line, one line per settlement day.

| Length | Field |
|---|---|
| 8 | Transaction |
| 8, 8, 8 | Dates of the file, the trade and the settlement |
| 9, 9, 9 | Highest, lowest and average rate, 4 decimals |
| 8, 8 | Trade and settlement date of the opening parameters |
| 9 | Opening rate, 4 decimals |
| 5 | Scenario, 2 decimals |
| 8, 8 | Trade and settlement date of the contracted trades |
| 8 | Number of trades |
| 13, 13 | Value in USD and BRL, 2 decimals |

The positions in the layout of B3 overlap by one. The lengths are right and add up to the line.

### CV

`CV<yymmdd>`, 50 characters per line: transaction (8), file date (8), settlement date (8), net value in USD (13) and in BRL (13), both with 2 decimals.

### MM

`Market.txt`, 113 characters per line. After sequence, fixed values and date (1-19): reference (20-25), product (26-28), series (29-32), periodic adjustment (33), expiry (34-41), calendar days (42-46), sign (47), market rate with 7 decimals (48-59), discount factor with 15 decimals (60-75), market value with 7 decimals (76-97), discount factor over the base rate with 15 decimals (98-113).

## Risk and margin

All files start with the date and use `;`. `BVMF;<number>;8` identifies an instrument: the last part says whether the number is an ISIN (`4`), a symbol (`8`) or an internal one (`H`). The order of these parts differs between files.

### MT

`MaximumTheoreticalMargin.csv`, with decimal commas. The header is `<date>;maximumTheoreticalMargin;<version>`. Then one line per instrument, followed by one per day of the holding period:

- `INSTRUMENT;<number>;<source>;BVMF;<reference price>;<ticker>`
- `MTM;<day>;<margin bought>;<margin sold>;<least collateral value, phi1>;<phi2>;`

### LD and LA

LD, `LLD.txt`: `BVMF;<source>;<number>;<ticker>;<limit>;`. LA, `LLDAdicional.txt`, starts the same way and ends with two numbers. No layout was found for these two.

### FP

`FatoresPrimitivosRisco.txt`: type (`02`), factor, name, kind of change (`1` percent, `2` basis points), factor group, exchange, instrument, source, base and interpolation base (252 or 360), compounding (`0` exponential, `1` linear, `2` price).

### FR

`FormulasRisco.txt`: type, formula, name.

### AI

`AgrupamentoInstrumentosPadronizados.txt`: type, group, exchange, instrument, source.

### PG

`ParametrosGruposInstrumentos.txt`: type, group, market, class, shortest time to close, liquidity limit, time for sub-portfolio 2, settlement time, settlement time at expiry, first and last expiry, generic model (`0`, `1`).

### MP and MO

MP: type, group, formula, factor, qualifier, its description, first and last expiry, independent factor (`0`, `1`). MO: type, group, exchange, underlying, source, formula, factor, qualifier, its description.

### CN

`CENLIQWEB.txt`, header `01;<yyyymmdd>;CENLIQWEB.TXT`. Type, factor, vertex, scenario, value with sign and 4 decimals according to the layout, three fixed zeros, kind of shock (`A` added, `M` multiplied).

### Risk scenarios

`CenariosTipoCurva`, `CenariosTipoSpot`, `CenariosTipoSuperficie`, `CenariosTipoPrecoReferencial`, each also for severities of 20, 25, 30, 35, 40 and 100 years (`...100Y`), and `MatrizRisco`.

| File of 2026-12-18 | Download |
|---|---|
| CenariosTipoSpot | 0.24 GB |
| CenariosTipoCurva | 0.59 GB |
| MatrizRisco | 0.77 GB |
| CenariosTipoPrecoReferencial | 1.37 GB |
| CenariosTipoSuperficie | **24.16 GB** |

One session of these five is 27 GB before unpacking. They serve clearing members that rebuild the margin model of B3.

## Fees

### TX, VA, UN and DI

`BVBG.072.02` (TX, the list says 072.01), `BVBG.024.01` (VA), `BVBG.043.01` (UN) and `BVBG.044.01` (DI). DI has, per segment, market, asset and expiry (`Sgmt`, `Mkt`, `Asst`, `XprtnCd`) and for day trades or not (`DayTradInd`), the trading fee (`XchgFeeUnitCost/Amt`) and the registration fee (`RegnFeeUnitCost/Amt`) in BRL. Field tables for TX, VA and UN follow when their parsers are written. TX is the one that the trade journal needs.

## Data from the website of B3

These answers feed pages of B3. They are not documented and can change without notice.

| Data | Address | Tested |
|---|---|---|
| Delayed quote | `cotacao.b3.com.br/mds/api/v1/instrumentQuotation/<ticker>` | Shares and traded options. Options without trades answer "Quotation not available" |
| Prices per minute | `cotacao.b3.com.br/mds/api/v1/DailyFluctuationHistory/<ticker>` | Latest session only, 15 minutes late, price without volume. Read by `delayed_quotes` for the provisional candles of today |
| Dividends | `sistemaswebb3-listados.b3.com.br/listedCompaniesProxy/CompanyCall/GetListedCashDividends/<base64 JSON>` | 343 entries for Petrobras |
| Index composition | `sistemaswebb3-listados.b3.com.br/indexProxy/indexCall/GetPortfolioDay/<base64 JSON>` | 76 shares of the Ibovespa, with weights |
| Company events | `.../CompanyCall/GetListedSupplementCompany/<base64 JSON>` | Timed out twice |

### Trades (NEGOCIOSAVISTA)

`https://arquivos.b3.com.br/rapinegocios/tickercsv/<yyyy-mm-dd>` answers a ZIP with one text file of all trades of a session, 75 to 160 MB packed and up to about 1.2 GB unpacked. It needs no captcha, unlike the other pages of that host, which are not used. Only about the last 20 sessions stay online. A day without a file answers with an empty body. Imported by the job `intraday_prices` as candles of five minutes.

Columns, separated by `;`: `DataReferencia` (session), `CodigoInstrumento` (ticker), `AcaoAtualizacao` (0 new, 2 cancelled), `PrecoNegocio` (three decimals, with a comma), `QuantidadeNegociada`, `HoraFechamento` (`HHMMSSmmm`, São Paulo), `CodigoIdentificadorNegocio` (counts up per ticker), `TipoSessaoPregao` (1 regular, 6 after the close), `DataNegocio` (day of the trade), and the codes of both brokers.

- Some files also hold rows of the session before, with its date in `DataNegocio` and times around 01:50. They are ignored.
- **B3 publishes some files with holes.** On 2026-12-21 the file of 16 December had almost no trades before 17:00, that of 17 December lacked about 11:30 to 12:15, and that of 18 December most trades before noon. The candles of an asset are stored only when open, high, low, close and quantity equal the daily bar. A session with fewer than 95% of its assets is tried again every day while it is online.
