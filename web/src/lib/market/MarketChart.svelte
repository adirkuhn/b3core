<script lang="ts">
	import { theme } from '#lib/theme.svelte.ts';
	import {
		CandlestickSeries,
		ColorType,
		createChart,
		createSeriesMarkers,
		HistogramSeries,
		LineSeries,
		LineStyle,
		type AutoscaleInfoProvider,
		type IChartApi,
		type ISeriesApi,
		type SeriesMarker,
		type Time
	} from 'lightweight-charts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { i18n, t } from '#lib/i18n/i18n.svelte.ts';
	import Info from '#lib/components/Info.svelte';
	import {
		formatChange,
		formatCompact,
		formatClock,
		formatDay,
		formatPrice,
		formatShortDay
	} from '#lib/i18n/format.ts';
	import {
		candlesOf,
		isIntraday,
		levelsFor,
		minutes,
		nearPrices,
		patternMarks,
		setupMarks,
		rsiLines,
		placeLabels,
		visibleBars,
		type HorizonChoice,
		type Interval,
		type ShortPeriod,
		type Level,
		type Period
	} from './chart.ts';
	import { figureName, horizonName } from './explain.ts';
	import {
		bollinger,
		directional,
		exponentialAverage,
		macd,
		onBalanceVolume,
		relativeStrength,
		stochastic,
		volumeAverage
	} from './indicators.ts';
	import { barTime, movingAverage, type Point } from './series.ts';
	import { faded } from './today.ts';
	import type { LiveCandle } from '#lib/realtime/live.ts';
	import { untrack } from 'svelte';
	import { mergeLevels, recentSignals, zoomRange, type LogicalRange } from './declutter.ts';
	import { mergeRows, type PlacedStrike, type StrikeInterest } from './workspace.ts';

	let {
		ticker,
		daily,
		analysis,
		strikes = [],
		expiry,
		idea,
		quote,
		gamma,
		session
	}: {
		ticker: string;
		daily: Schemas['Bar'][];
		analysis: Schemas['Analysis'];
		strikes?: StrikeInterest[];
		expiry?: string | undefined;
		idea?: Schemas['Levels'] | undefined;
		/** The delayed quote, only while it is newer than the last close. */
		quote?: Schemas['DelayedQuote'] | undefined;
		/** Walls and flip of the open options, drawn while no idea is chosen. */
		gamma?: Schemas['GammaLevels'] | undefined;
		/** Today's candle from the quote of Profit, updated in place. */
		session?: LiveCandle | undefined;
	} = $props();

	type Overlay = 'ema9' | 'ema21' | 'sma20' | 'sma50' | 'sma200' | 'bollinger';
	type Pane = 'volume' | 'rsi' | 'macd' | 'stochastic' | 'adx' | 'obv';
	type Mark = 'patterns' | 'all_signals' | 'swings' | 'gamma' | 'ladder';
	const overlays: { key: Overlay; label: string; color: string; style?: LineStyle }[] = $derived([
		{ key: 'ema9', label: t('chart.ema9'), color: '--average-3' },
		{ key: 'ema21', label: t('chart.ema21'), color: '--average-4' },
		{ key: 'sma20', label: t('chart.sma20'), color: '--average-1' },
		{ key: 'sma50', label: t('chart.sma50'), color: '--average-2' },
		{ key: 'sma200', label: t('chart.sma200'), color: '--ink', style: LineStyle.Dashed },
		{ key: 'bollinger', label: t('chart.bollinger'), color: '--muted', style: LineStyle.Dotted }
	]);
	const panes: { key: Pane; label: string }[] = $derived([
		{ key: 'volume', label: t('ind.volume') },
		{ key: 'rsi', label: t('ind.rsi') },
		{ key: 'macd', label: t('ind.macd') },
		{ key: 'stochastic', label: t('ind.stochastic') },
		{ key: 'adx', label: t('ind.adx') },
		{ key: 'obv', label: t('ind.obv') }
	]);
	// Patterns and swings belong to daily candles, and small screens have no room for the contracts.
	const usable = (m: Mark) => (m === 'ladder' ? !narrow : !isIntraday(interval));
	const marks: { key: Mark; label: string }[] = $derived([
		{ key: 'patterns', label: t('chart.patterns') },
		{ key: 'all_signals', label: t('signal.all') },
		{ key: 'swings', label: t('chart.swings') },
		{ key: 'gamma', label: t('chart.gamma') },
		{ key: 'ladder', label: t('chart.ladder') }
	]);

	// The default is quiet: one average, the volume and the patterns; everything else is a click away.
	const usual: Record<Overlay | Pane | Mark, boolean> = {
		ema9: false,
		ema21: false,
		sma20: true,
		sma50: false,
		sma200: false,
		bollinger: false,
		volume: true,
		rsi: false,
		macd: false,
		stochastic: false,
		adx: false,
		obv: false,
		patterns: true,
		all_signals: false,
		swings: false,
		gamma: false,
		ladder: false
	};
	// Only the last signals are marked, without text: their names are in the list below and on hover.
	const signalCount = 5;
	let shown = $state({ ...usual });
	let menuOpen = $state(false);
	const count = $derived(
		Object.entries(shown).filter(
			([k, on]) => on && k !== 'ladder' && !(isIntraday(interval) && marks.some((m) => m.key === k))
		).length
	);
	const openPanes = $derived(panes.filter((p) => shown[p.key]));

	let interval = $state<Interval>('day');
	let period = $state<Period>('1Y');
	// Short candles start with a week, so that each stays wide enough to read.
	let picked = $state<ShortPeriod>();
	const shortPeriod = $derived(picked ?? (['5m', '15m', '30m'].includes(interval) ? '5D' : '1M'));
	let horizon = $state<HorizonChoice>('all');
	const longer = ['day', 'week', 'month'] as const;
	const intervalName = (value: Interval) =>
		isIntraday(value) ? `${value.slice(0, -1)} min` : t(`chart.${value}`);
	const levelChoice = (value: HorizonChoice) => (value === 'all' ? t('chart.all') : horizonName(value));
	const choices = $derived<HorizonChoice[]>(['all', ...analysis.horizons.map((h) => h.horizon)]);

	// All but the days come from the API on demand; days come with the page.
	let fetched = $state<Partial<Record<Interval, Schemas['Bar'][]>>>({});
	let failed = $state(false);
	const bars = $derived(interval === 'day' ? daily : fetched[interval]);
	$effect(() => {
		void ticker;
		fetched = {};
	});
	$effect(() => {
		const wanted = interval;
		if (wanted === 'day' || fetched[wanted]) return;
		failed = false;
		const path = { ticker };
		call(
			api.GET('/api/v1/assets/{ticker}/bars', { params: { path, query: { interval: wanted, limit: 1300 } } })
		)
			.then((list) => (fetched = { ...fetched, [wanted]: list.items }))
			.catch(() => (failed = true));
	});

	const close = $derived(daily.at(-1)?.close ?? 0);
	const levels = $derived(levelsFor(analysis.horizons, horizon, close));
	const figure = $derived(
		horizon === 'all' ? undefined : analysis.horizons.find((h) => h.horizon === horizon)?.figure
	);

	let box = $state<HTMLDivElement>();
	// The chart drawn, and the range of bars of the period chosen, for the zoom.
	let drawnChart = $state.raw<IChartApi>();
	let drawnCandles = $state.raw<ISeriesApi<'Candlestick'>>();
	// A candle not closed: drawn in outline at half strength.
	function unclosed<T extends { open: number; close: number }>(candle: T) {
		const edge = faded(color(candle.close >= candle.open ? '--rise' : '--fall'));
		const fill = candle.close >= candle.open ? color('--surface') : edge;
		return { ...candle, color: fill, borderColor: edge, wickColor: edge };
	}
	// The quotes of Profit move today's candle without drawing the chart again.
	$effect(() => {
		if (interval !== 'day' || !session || !drawnCandles) return;
		drawnCandles.update(unclosed({ ...session, time: session.date as Time }));
	});
	let fitted = $state.raw<LogicalRange>();
	function zoom(factor: number, anchor?: number) {
		const range = drawnChart?.timeScale().getVisibleLogicalRange();
		if (!drawnChart || !range) return;
		drawnChart
			.timeScale()
			.setVisibleLogicalRange(zoomRange(range, anchor ?? (range.from + range.to) / 2, factor));
	}
	function fit() {
		if (fitted) drawnChart?.timeScale().setVisibleLogicalRange(fitted);
	}
	function show(date: string) {
		const index = bars?.findIndex((b) => b.date === date) ?? -1;
		const range = drawnChart?.timeScale().getVisibleLogicalRange();
		if (index < 0 || !range) return;
		const half = (range.to - range.from) / 2;
		drawnChart?.timeScale().setVisibleLogicalRange({ from: index - half, to: index + half });
		hovered = date;
	}
	const signals = $derived(
		interval === 'day' && shown.patterns
			? recentSignals(
					analysis.chart?.patterns ?? [],
					analysis.chart?.setups ?? [],
					new Set(daily.map((b) => b.date)),
					shown.all_signals ? Infinity : signalCount
				)
			: []
	);
	const hoveredSignals = $derived(signals.filter((s) => s.date === legendBar?.date));
	const dark = $derived(theme.dark);
	// Small screens have no room for names beside the chart, only for prices on the axis.
	let narrow = $state(matchMedia('(max-width: 62rem)').matches);
	let hovered = $state<string>();
	const legendBar = $derived(bars?.find((b) => String(barTime(b)) === hovered) ?? bars?.at(-1));
	const legendIndex = $derived(legendBar && bars ? bars.indexOf(legendBar) : -1);
	const legendChange = $derived(
		bars && legendIndex > 0 && legendBar
			? legendBar.close / (bars[legendIndex - 1]?.close ?? 1) - 1
			: undefined
	);

	$effect(() => {
		const size = matchMedia('(max-width: 62rem)');
		const update = () => (narrow = size.matches);
		size.addEventListener('change', update);
		return () => size.removeEventListener('change', update);
	});

	// The canvas cannot use CSS variables, so this resolves them.
	function color(name: string): string {
		if (!box) return '#888';
		const probe = document.createElement('span');
		probe.style.color = `var(${name})`;
		box.append(probe);
		const value = getComputedStyle(probe).color;
		probe.remove();
		return value;
	}

	type Label = { y: number; text: string; note?: string; value: number; color: string; pinned?: boolean };
	type Band = { top: number; height: number; color: string };
	let labels = $state<(Label & { ly: number })[]>([]);
	let bands = $state<Band[]>([]);
	let placed = $state<PlacedStrike[]>([]);
	const most = $derived(Math.max(1, ...placed.map((s) => Math.max(s.calls, s.puts))));

	const levelName = (l: Level) => t(l.kind === 'support' ? 'chart.support' : 'chart.resistance');
	const horizonsOf = (l: Level) => l.horizons.map((h) => t(`chart.${h}`)).join(' + ');

	const line = (points: Point[]) => points.map((p) => ({ time: p.time as Time, value: p.value }));
	const priceLine = (series: ISeriesApi<'Line'>, price: number, title: string, c: string) =>
		series.createPriceLine({
			price,
			color: c,
			lineWidth: 1,
			lineStyle: LineStyle.Dashed,
			axisLabelVisible: true,
			title
		});

	$effect(() => {
		if (!box || !bars?.length) return;
		void dark; // Draws again with the other colours.
		const locale = i18n.locale; // and in the other language.
		const data = bars;
		const official = data.filter((b) => !b.provisional); // only these know the volume
		const live = isIntraday(interval) ? quote : undefined;
		const chart: IChartApi = createChart(box, {
			autoSize: true,
			layout: {
				background: { type: ColorType.Solid, color: color('--surface') },
				textColor: color('--muted'),
				fontFamily: getComputedStyle(box).fontFamily,
				fontSize: 13,
				panes: { separatorColor: color('--line'), enableResize: false }
			},
			grid: { vertLines: { visible: false }, horzLines: { color: color('--line') } },
			rightPriceScale: { borderVisible: false },
			timeScale: {
				borderColor: color('--line'),
				rightOffset: 4,
				timeVisible: isIntraday(interval),
				secondsVisible: false
			},
			// One formatter serves every scale: volumes and OBV by the million are told short.
			localization: {
				locale,
				priceFormatter: (p: number) => (Math.abs(p) >= 1e6 ? formatCompact(p) : formatPrice(p))
			},
			crosshair: { mode: 0 },
			// The wheel scrolls the page; Ctrl + wheel and the pinch zoom, below.
			handleScroll: { mouseWheel: false, pressedMouseMove: true, horzTouchDrag: true, vertTouchDrag: false },
			handleScale: { mouseWheel: false, pinch: true, axisPressedMouseMove: true, axisDoubleClickReset: true }
		});
		// Rising candles are hollow, so that the direction does not depend on colour.
		const candles = chart.addSeries(CandlestickSeries, {
			upColor: color('--surface'),
			borderUpColor: color('--rise'),
			wickUpColor: color('--rise'),
			downColor: color('--fall'),
			borderDownColor: color('--fall'),
			wickDownColor: color('--fall'),
			priceLineVisible: false,
			// On the axis, a level at the last price would show the same number twice.
			lastValueVisible: !narrow || !(live || levels.some((l) => Math.abs(l.price / close - 1) < 0.005))
		});
		candles.setData(
			data.map((b) => {
				const candle = { time: barTime(b) as Time, open: b.open, high: b.high, low: b.low, close: b.close };
				return b.provisional ? unclosed(candle) : candle;
			})
		);
		// Today's candle of Profit replaces the provisional one, or follows the last.
		const today = untrack(() => session);
		if (interval === 'day' && today) candles.update(unclosed({ ...today, time: today.date as Time }));
		drawnCandles = candles;
		// Volumes are in reais by the billion: the axis tells them short.
		const compact = { type: 'custom' as const, formatter: formatCompact, minMove: 1 };
		const addLine = (
			points: Point[],
			c: string,
			pane = 0,
			style = LineStyle.Solid,
			title = '',
			format?: typeof compact
		) => {
			const s = chart.addSeries(
				LineSeries,
				{
					color: c,
					lineWidth: 2,
					lineStyle: style,
					priceLineVisible: false,
					lastValueVisible: pane > 0,
					crosshairMarkerVisible: false,
					title,
					...(format ? { priceFormat: format } : {})
				},
				pane
			);
			s.setData(line(points));
			return s;
		};

		// Averages and bands on the price.
		for (const o of overlays) {
			if (!shown[o.key]) continue;
			const c = color(o.color);
			if (o.key === 'bollinger') {
				const b = bollinger(data);
				addLine(b.upper, c, 0, o.style);
				addLine(b.lower, c, 0, o.style);
			} else if (o.key.startsWith('ema')) {
				addLine(exponentialAverage(data, Number(o.key.slice(3))), c, 0, o.style);
			} else {
				addLine(movingAverage(data, Number(o.key.slice(3))), c, 0, o.style);
			}
		}

		// Indicators with their own scale get their own pane, never a second axis.
		openPanes.forEach((p, k) => {
			const pane = k + 1;
			if (p.key === 'volume') {
				const v = chart.addSeries(
					HistogramSeries,
					{ priceFormat: compact, priceLineVisible: false, lastValueVisible: false },
					pane
				);
				v.setData(
					official.map((b) => ({
						time: barTime(b) as Time,
						value: b.volume,
						color: color(b.close >= b.open ? '--rise' : '--fall')
					}))
				);
				addLine(
					volumeAverage(official),
					color('--average-2'),
					pane,
					LineStyle.Solid,
					t('ind.volume'),
					compact
				);
			} else if (p.key === 'rsi') {
				const s = addLine(relativeStrength(data), color('--accent'), pane, LineStyle.Solid, 'RSI');
				priceLine(s, 70, '70', color('--muted'));
				priceLine(s, 30, '30', color('--muted'));
				if (shown.patterns && interval === 'day') {
					const days = new Set(data.map((b) => b.date));
					for (const l of rsiLines(analysis.chart?.setups ?? [], days)) {
						const c = color(l.bias === 'bearish' ? '--fall' : '--rise');
						addLine(l.points, c, pane, LineStyle.Dashed);
					}
				}
			} else if (p.key === 'macd') {
				const m = macd(data);
				const h = chart.addSeries(
					HistogramSeries,
					{ priceLineVisible: false, lastValueVisible: false },
					pane
				);
				h.setData(
					m.histogram.map((x) => ({
						time: x.time as Time,
						value: x.value,
						color: color(x.value >= 0 ? '--rise' : '--fall')
					}))
				);
				addLine(m.line, color('--average-3'), pane, LineStyle.Solid, 'MACD');
				addLine(m.signal, color('--average-2'), pane, LineStyle.Solid, t('chart.trigger'));
			} else if (p.key === 'stochastic') {
				const s = stochastic(data);
				const k = addLine(s.k, color('--average-3'), pane, LineStyle.Solid, '%K');
				addLine(s.d, color('--average-2'), pane, LineStyle.Solid, '%D');
				priceLine(k, 80, '80', color('--muted'));
				priceLine(k, 20, '20', color('--muted'));
			} else if (p.key === 'adx') {
				const d = directional(data);
				const a = addLine(d.adx, color('--ink'), pane, LineStyle.Solid, 'ADX');
				addLine(d.plus, color('--rise'), pane, LineStyle.Solid, '+DI');
				addLine(d.minus, color('--fall'), pane, LineStyle.Dashed, '−DI');
				priceLine(a, 25, '25', color('--muted'));
			} else {
				addLine(onBalanceVolume(official), color('--accent'), pane, LineStyle.Solid, 'OBV').applyOptions({
					priceFormat: compact
				});
			}
			chart.panes()[pane]?.setHeight(144);
		});

		// Levels: their lines carry no text; the names stand beside the axis.
		const drawn: (Label & { low?: number; high?: number })[] = [];
		for (const l of levels) {
			const c = color(l.kind === 'support' ? '--rise' : '--fall');
			candles.createPriceLine({
				price: l.price,
				color: c,
				// With an idea chosen, its own lines stand out over the levels.
				lineWidth: idea ? 1 : l.shared ? 3 : 2,
				lineStyle: LineStyle.Solid,
				axisLabelVisible: narrow,
				title: ''
			});
			drawn.push({
				y: 0,
				text: levelName(l),
				value: l.price,
				color: c,
				note: horizonsOf(l),
				low: l.low,
				high: l.high
			});
		}
		if (live) {
			const c = color('--ink');
			candles.createPriceLine({
				price: live.price,
				color: c,
				lineWidth: 1,
				lineStyle: LineStyle.Dotted,
				axisLabelVisible: narrow,
				title: ''
			});
			drawn.push({
				y: 0,
				text: t('today.line', { minutes: live.delay_minutes }),
				value: live.price,
				color: c
			});
		}
		const decision = analysis.chart?.decision;
		if (decision?.trigger !== undefined && !idea) {
			const c = color('--accent');
			candles.createPriceLine({
				price: decision.trigger,
				color: c,
				lineWidth: 2,
				lineStyle: LineStyle.Dashed,
				axisLabelVisible: narrow,
				title: ''
			});
			drawn.push({ y: 0, text: t('chart.trigger'), value: decision.trigger, color: c });
		}
		if (gamma && shown.gamma && !idea && !isIntraday(interval)) {
			const wall = (price: number | undefined, text: string, name: string, style: LineStyle) => {
				if (price === undefined) return;
				const c = color(name);
				candles.createPriceLine({
					price,
					color: c,
					lineWidth: 1,
					lineStyle: style,
					axisLabelVisible: narrow,
					title: ''
				});
				drawn.push({ y: 0, text, value: price, color: c });
			};
			wall(gamma.call_wall, t('chart.call_wall'), '--fall', LineStyle.LargeDashed);
			wall(gamma.put_wall, t('chart.put_wall'), '--rise', LineStyle.LargeDashed);
			wall(gamma.flip, t('chart.flip'), '--muted', LineStyle.SparseDotted);
		}
		if (idea) {
			const add = (price: number | undefined, text: string, name: string, style: LineStyle) => {
				if (price === undefined) return;
				const c = color(name);
				candles.createPriceLine({
					price,
					color: c,
					lineWidth: 3,
					lineStyle: style,
					axisLabelVisible: true,
					title: ''
				});
				drawn.push({ y: 0, text, value: price, color: c, pinned: true });
			};
			add(idea.entry, t('chart.entry'), '--accent', LineStyle.Solid);
			add(idea.stop_lower, t('chart.stop'), '--bad', LineStyle.Dashed);
			add(idea.stop_upper, t('chart.stop'), '--bad', LineStyle.Dashed);
			add(idea.target_lower, t('chart.target'), '--rise', LineStyle.Dashed);
			add(idea.target_upper, t('chart.target'), '--rise', LineStyle.Dashed);
		}

		// Trend lines and the figure belong to the bars of their horizon.
		const onScale = (h: Schemas['HorizonAnalysis']) => h.interval === interval;
		const lineOf = (l: Schemas['TrendLine'], c: string, style: LineStyle, width: 1 | 2 | 3 = 2) => {
			const points = [l.from, l.to].filter((p, i, all) => i === 0 || p.date > (all[0]?.date ?? ''));
			if (points.length < 2) return;
			chart
				.addSeries(LineSeries, {
					color: c,
					lineWidth: width,
					lineStyle: style,
					priceLineVisible: false,
					lastValueVisible: false,
					crosshairMarkerVisible: false
				})
				.setData(points.map((p) => ({ time: p.date as Time, value: p.price })));
		};
		for (const h of analysis.horizons) {
			if ((horizon === 'all' || horizon === h.horizon) && h.line && onScale(h)) {
				lineOf(h.line, color('--ink'), LineStyle.Dotted);
			}
		}
		const owner = analysis.horizons.find((h) => h.horizon === horizon);
		if (figure && owner && onScale(owner)) {
			const c = color(figure.direction === 'bearish' ? '--fall' : '--rise');
			const points = figure.points.filter((p, i, all) => i === 0 || p.date > (all[i - 1]?.date ?? ''));
			chart
				.addSeries(LineSeries, {
					color: color('--muted'),
					lineWidth: 1,
					lineStyle: LineStyle.Solid,
					priceLineVisible: false,
					lastValueVisible: false,
					crosshairMarkerVisible: false,
					pointMarkersVisible: true
				})
				.setData(points.map((p) => ({ time: p.date as Time, value: p.price })));
			lineOf(figure.line, c, LineStyle.Solid, 3);
			if (figure.other) lineOf(figure.other, color('--muted'), LineStyle.Dashed, 1);
			drawn.push({ y: 0, text: t('chart.neckline'), value: figure.line.to.price, color: c });
			if (figure.target !== undefined) {
				candles.createPriceLine({
					price: figure.target,
					color: c,
					lineWidth: 2,
					lineStyle: LineStyle.SparseDotted,
					axisLabelVisible: narrow,
					title: ''
				});
				drawn.push({
					y: 0,
					text: `${t('chart.target')} · ${figureName(figure.kind)}`,
					value: figure.target,
					color: c
				});
			}
		}

		const n = isIntraday(interval) ? candlesOf(data, shortPeriod) : visibleBars(period, interval);
		// Every level stays in view, but candles of minutes move too little for the far ones.
		const all = drawn.map((d) => d.value);
		const prices = isIntraday(interval) ? nearPrices(all, data.slice(-n)) : all;
		const provider: AutoscaleInfoProvider = (original) => {
			const info = original();
			if (!info?.priceRange || !prices.length) return info;
			const { minValue, maxValue } = info.priceRange;
			return {
				...info,
				priceRange: { minValue: Math.min(minValue, ...prices), maxValue: Math.max(maxValue, ...prices) }
			};
		};
		candles.applyOptions({ autoscaleInfoProvider: provider });

		// Patterns and swing points as marks on the candles of their bars.
		const dates = new Set(data.map((b) => b.date));
		const patterns =
			interval === 'day'
				? (analysis.chart?.patterns ?? [])
				: interval === 'week'
					? (analysis.horizons.find((h) => h.horizon === 'long')?.patterns ?? [])
					: [];
		const pivots = interval === 'day' ? (analysis.chart?.pivots ?? []) : [];
		const setups = analysis.chart?.setups ?? [];
		const marked = new Set(signals.map((s) => s.date));
		const markers: SeriesMarker<Time>[] = [
			...(shown.patterns
				? patternMarks(
						patterns.filter((p) => dates.has(p.date) && (interval !== 'day' || marked.has(p.date)))
					)
				: []
			).map((m) => ({
				time: m.date as Time,
				position: m.bias === 'bearish' ? ('aboveBar' as const) : ('belowBar' as const),
				shape:
					m.bias === 'bearish' ? ('arrowDown' as const) : m.bias ? ('arrowUp' as const) : ('circle' as const),
				color: color(m.bias === 'bearish' ? '--fall' : m.bias ? '--rise' : '--muted'),
				// Weeks have no list below, so they keep their initials.
				text: interval === 'day' ? '' : m.text
			})),
			...(shown.patterns && interval === 'day'
				? setupMarks(setups.filter((m) => dates.has(m.date) && marked.has(m.date)))
				: []
			).map((m) => ({
				time: m.date as Time,
				position: m.position,
				shape: 'square' as const,
				color: color(m.bias === 'bearish' ? '--fall' : '--rise'),
				text: ''
			})),
			...(shown.swings ? pivots.filter((p) => dates.has(p.date)) : []).map((p) => ({
				time: p.date as Time,
				position: p.kind === 'high' ? ('aboveBar' as const) : ('belowBar' as const),
				shape: 'circle' as const,
				size: 0.6,
				color: color('--muted'),
				text: ''
			}))
		].toSorted((a, b) => String(a.time).localeCompare(String(b.time)));
		createSeriesMarkers(candles, markers);

		const range = { from: Math.max(0, data.length - n) - 2, to: data.length + 3 };
		chart.timeScale().setVisibleLogicalRange(range);
		drawnChart = chart;
		fitted = range;
		// Ctrl + wheel, and the pinch of a trackpad, zoom around the mouse; the wheel alone scrolls the page.
		const wheel = (event: WheelEvent) => {
			if (!event.ctrlKey) return;
			event.preventDefault();
			const anchor = chart.timeScale().coordinateToLogical(event.offsetX) ?? undefined;
			zoom(event.deltaY > 0 ? 1.15 : 1 / 1.15, anchor);
		};
		box.addEventListener('wheel', wheel, { passive: false });
		chart.subscribeCrosshairMove(({ time }) => (hovered = time?.toString()));

		// The names, the zones and the open contracts follow the price scale.
		let frame = 0;
		const place = () => {
			cancelAnimationFrame(frame);
			frame = requestAnimationFrame(() => {
				const height = chart.panes()[0]?.getHeight() ?? box?.clientHeight ?? 0;
				const y = (p: number) => candles.priceToCoordinate(p);
				bands = drawn.flatMap((d) => {
					if (d.low === undefined || d.high === undefined) return [];
					const top = y(d.high);
					const bottom = y(d.low);
					return top === null || bottom === null
						? []
						: [{ top, height: Math.max(2, bottom - top), color: d.color }];
				});
				const atr = analysis.chart?.indicators.atr ?? 0;
				labels = placeLabels(
					mergeLevels(drawn, atr / 2, 6, close).flatMap((d) => {
						const at = y(d.value);
						return at === null || at < 0 || at > height ? [] : [{ ...d, y: at }];
					}),
					40,
					height - 20
				);
				placed = mergeRows(
					strikes.flatMap((s) => {
						const at = y(s.strike);
						return at === null || at < 60 || at > height - 10 || !(s.calls + s.puts) ? [] : [{ ...s, y: at }];
					}),
					16
				);
			});
		};
		chart.timeScale().subscribeVisibleLogicalRangeChange(place);
		const resized = new ResizeObserver(place);
		resized.observe(box);
		place();
		const node = box;
		return () => {
			cancelAnimationFrame(frame);
			resized.disconnect();
			node.removeEventListener('wheel', wheel);
			drawnChart = undefined;
			drawnCandles = undefined;
			chart.remove();
		};
	});
</script>

{#snippet choice<T extends string>(
	name: string,
	id: string,
	values: readonly T[],
	chosen: string,
	label: (value: T) => string,
	pick: (value: T) => void
)}
	<span class="name" {id}>{name}</span>
	<div class="seg" role="group" aria-labelledby={id}>
		{#each values as value (value)}
			<button type="button" aria-pressed={chosen === value} onclick={() => pick(value)}>
				{label(value)}
			</button>
		{/each}
	</div>
{/snippet}

<figure style:--panes={openPanes.length}>
	<div class="toolbar">
		<div class="group candles">
			<span class="name" id="interval">{t('chart.candles')}</span>
			{#each [minutes, longer] as values, i (i)}
				<div class="seg" role="group" aria-labelledby="interval">
					{#each values as value (value)}
						<button type="button" aria-pressed={interval === value} onclick={() => (interval = value)}>
							{intervalName(value)}
						</button>
					{/each}
				</div>
			{/each}
		</div>
		<!-- Nine buttons do not fit on a phone. -->
		<label class="group pick">
			<span class="name">{t('chart.candles')}</span>
			<select bind:value={interval}>
				{#each [...minutes, ...longer] as value (value)}<option {value}>{intervalName(value)}</option>{/each}
			</select>
		</label>
		<div class="group">
			{#if isIntraday(interval)}
				{@render choice(
					t('chart.period'),
					'period',
					['1D', '5D', '1M', 'max'] as const,
					shortPeriod,
					(v) => t(`chart.${v}`),
					(v) => (picked = v)
				)}
			{:else}
				{@render choice(
					t('chart.period'),
					'period',
					['3M', '6M', '1Y', '2Y'] as const,
					period,
					(v) => t(`chart.${v}`),
					(v) => (period = v)
				)}
			{/if}
		</div>
		{#if choices.length > 1}
			<div class="group">
				{@render choice(t('chart.levels'), 'horizon', choices, horizon, levelChoice, (v) => (horizon = v))}
			</div>
		{/if}
		<div class="seg zoom" role="group" aria-label={t('chart.zoom_help')} title={t('chart.zoom_help')}>
			<button type="button" aria-label={t('chart.zoom_out')} onclick={() => zoom(1.4)}>−</button>
			<button type="button" aria-label={t('chart.zoom_in')} onclick={() => zoom(1 / 1.4)}>+</button>
			<button type="button" onclick={fit}>{t('chart.fit')}</button>
		</div>
		<button
			type="button"
			class="open"
			aria-expanded={menuOpen}
			aria-controls="indicators"
			onclick={() => (menuOpen = !menuOpen)}
		>
			{t('chart.indicators', { n: count })}
			<span aria-hidden="true">{menuOpen ? '▴' : '▾'}</span>
		</button>
	</div>
	{#if menuOpen}
		<!-- Over the chart, not on it, so that every change shows at once. -->
		<div class="menu" id="indicators">
			<fieldset class="two">
				<legend>{t('chart.on_price')}</legend>
				{#each overlays as o (o.key)}
					<label>
						<input type="checkbox" bind:checked={shown[o.key]} />
						<i style:--key="var({o.color})"></i>{o.label}
					</label>
				{/each}
			</fieldset>
			<fieldset class="two">
				<legend>{t('chart.in_panes')}</legend>
				{#each panes as p (p.key)}
					<label><input type="checkbox" bind:checked={shown[p.key]} />{p.label}</label>
				{/each}
			</fieldset>
			{#if marks.some((m) => usable(m.key))}
				<fieldset>
					<legend>{t('chart.marks')}</legend>
					{#each marks as m (m.key)}
						{#if usable(m.key)}
							<label><input type="checkbox" bind:checked={shown[m.key]} />{m.label}</label>
						{/if}
					{/each}
				</fieldset>
			{/if}
			<button type="button" class="reset" onclick={() => (shown = { ...usual })}>{t('chart.reset')}</button>
		</div>
	{/if}
	<div class="box">
		<div class="chart" bind:this={box} role="img" aria-label={t('chart.label', { ticker })}></div>
		{#if !bars}
			<p class="loading">{failed ? t('chart.failed') : t('chart.loading')}</p>
		{:else if !bars.length}
			<p class="loading">{t('chart.no_candles')}</p>
		{/if}
		{#if legendBar}
			<p class="legend" aria-hidden="true">
				<span>
					<b>{formatDay(legendBar.date)}{legendBar.time ? `, ${formatClock(legendBar.time)}` : ''}</b>
				</span>
				<span class="more">{t('chart.open')} <b>{formatPrice(legendBar.open)}</b></span>
				<span class="more">{t('chart.high')} <b>{formatPrice(legendBar.high)}</b></span>
				<span class="more">{t('chart.low')} <b>{formatPrice(legendBar.low)}</b></span>
				<span>
					{t('chart.close')} <b>{formatPrice(legendBar.close)}</b>
					{#if legendChange !== undefined}
						<span class={legendChange < 0 ? 'fall' : 'rise'}>{formatChange(legendChange)}</span>
					{/if}
				</span>
				{#each hoveredSignals as signal (signal.name)}
					<span class={signal.bias === 'bearish' ? 'fall' : signal.bias ? 'rise' : ''}>
						<b>{signal.name}</b>
					</span>
				{/each}
				{#if legendBar.provisional}
					<span>{t('today.provisional')}</span>
				{:else}
					<span class="more">{t('chart.volume')} <b>R$ {formatCompact(legendBar.volume)}</b></span>
				{/if}
			</p>
		{/if}
		<div class={['bands', { wide: shown.ladder && strikes.length }]} aria-hidden="true">
			{#each bands as band, i (i)}
				<div
					class="band"
					style:top="{band.top}px"
					style:height="{band.height}px"
					style:--c={band.color}
				></div>
			{/each}
		</div>
		<!-- The table of horizons has the same levels as text. -->
		<div class="names" aria-hidden="true">
			{#each labels as label, i (i)}
				<span class="tick" style:top="{label.y}px" style:--c={label.color}></span>
				<span
					class={['label', { pinned: label.pinned, quiet: idea && !label.pinned }]}
					style:top="{label.ly}px"
					style:--c={label.color}
				>
					<b>{label.text} {formatPrice(label.value)}</b>
					{#if label.note}<small>{label.note}</small>{/if}
				</span>
			{/each}
		</div>
		{#if shown.ladder && strikes.length}
			<!-- The option table has the same numbers as text. -->
			<div class="ladder" aria-hidden="true">
				<span class="head">
					{expiry ? t('chart.strikes', { day: formatShortDay(expiry) }) : t('chart.ladder')}<br />
					<i class="calls"></i>{t('chart.calls')} <i class="puts"></i>{t('chart.puts')}
				</span>
				{#each placed as s (s.strike)}
					<div class="strike" style:top="{s.y}px">
						<span class="price">{formatPrice(s.strike)}</span>
						<span class="bars">
							<i class="calls" style:width="{(s.calls / most) * 100}%"></i>
							<i class="puts" style:width="{(s.puts / most) * 100}%"></i>
						</span>
						<span class="count">{formatCompact(s.calls + s.puts)}</span>
					</div>
				{/each}
			</div>
		{/if}
	</div>
	<figcaption>
		{#if levels.length}<span class="zones">{t('chart.key.zones')}</span>{/if}
		{#if analysis.horizons.some((h) => h.line && h.interval === interval)}
			<span style:--c="var(--ink)" style:--s="dotted">{t('chart.key.trend')}</span>
		{/if}
		{#if shown.patterns && !isIntraday(interval)}<span class="arrows">{t('chart.key.patterns')}</span>{/if}
		{#if shown.patterns && interval === 'day' && analysis.chart?.setups.length}
			<span class="plain">
				{t('chart.key.setups')}
				{#each [...new Set(analysis.chart.setups.map((s) => s.name))] as name (name)}
					<Info label={t(`setup.${name}`)}>{t(`setup.${name}.help`)}</Info>
				{/each}
			</span>
		{/if}
		{#if figure}
			<span style:--c="var(--accent)">{t('chart.key.figure', { name: figureName(figure.kind) })}</span>
		{/if}
		{#if idea}<span style:--c="var(--accent)">{t('chart.key.idea')}</span>{/if}
		{#if gamma && shown.gamma && !idea && !isIntraday(interval)}
			<span style:--c="var(--fall)" style:--s="dashed">{t('chart.key.gamma')}</span>
		{/if}
		{#if isIntraday(interval)}
			{#if bars?.some((b) => b.provisional)}<span class="plain">{t('today.key')}</span>{/if}
			<span class="plain">{t('chart.daily_basis')}</span>
			{#if bars?.length}
				<span class="plain">
					{t('chart.minutes_span', {
						from: formatDay(bars[0]?.date ?? ''),
						to: formatDay(bars.at(-1)?.date ?? '')
					})}
				</span>
			{/if}
		{:else if bars?.[0] && bars.length < visibleBars(period, interval)}
			<span class="plain">{t('chart.since', { day: formatDay(bars[0].date) })}</span>
		{/if}
	</figcaption>
</figure>
{#if signals.length}
	<section class="signals" aria-labelledby="signals-title">
		<h3 id="signals-title">{t('signal.title')}</h3>
		<ol>
			{#each signals as signal (signal.date + signal.name)}
				<li>
					<button type="button" onclick={() => show(signal.date)} title={t('signal.go')}>
						<span class="day">{formatDay(signal.date)}</span>
						<b class={signal.bias === 'bearish' ? 'fall' : signal.bias ? 'rise' : ''}>
							{signal.bias === 'bearish' ? '▼' : signal.bias ? '▲' : '●'}
							{signal.name}
						</b>
					</button>
					<span class="meaning">{signal.meaning}</span>
				</li>
			{/each}
		</ol>
	</section>
{/if}

<style>
	.signals {
		display: grid;
		gap: 0.4rem;
		padding: 0.75rem 1rem 1rem;
		border-top: 1px solid var(--line);
	}
	.signals h3 {
		font-size: 1rem;
	}
	.signals ol {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.signals li {
		display: grid;
		grid-template-columns: minmax(14rem, max-content) 1fr;
		gap: 0.2rem 1rem;
	}
	.signals li button {
		display: flex;
		gap: 0.6rem;
		padding: 0;
		border: 0;
		background: none;
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.signals .day {
		color: var(--muted);
		font-variant-numeric: tabular-nums;
	}
	.signals .meaning {
		color: var(--muted);
		max-width: 75ch;
	}
	.signals .rise {
		color: var(--rise-text, var(--rise));
	}
	.signals .fall {
		color: var(--fall-text, var(--fall));
	}
	@media (max-width: 40rem) {
		.signals li {
			grid-template-columns: 1fr;
		}
	}
	.toolbar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem 1.75rem;
		padding: 0.75rem 1rem;
		border-bottom: 1px solid var(--line);
	}
	.group {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		max-width: 100%;
	}
	.name {
		color: var(--muted);
		font-size: 0.9rem;
	}
	.seg {
		display: inline-flex;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		max-width: 100%;
		overflow-x: auto;
		scrollbar-width: none;
		background: var(--surface);
	}
	.seg > :global(*) {
		flex: none;
	}
	.seg button {
		border: 0;
		border-right: 1px solid var(--line);
		border-radius: 0;
		padding: 0.4rem 0.8rem;
		background: none;
		color: var(--ink);
		white-space: nowrap;
	}
	.seg button:last-child {
		border-right: 0;
	}
	.seg button[aria-pressed='true'] {
		background: var(--accent);
		color: var(--on-accent);
		font-weight: 600;
	}
	.open {
		gap: 0.5rem;
		margin-left: auto;
	}
	.open[aria-expanded='true'] {
		background: var(--good-tint);
	}
	.pick {
		display: none;
	}
	.menu {
		display: grid;
		grid-template-columns: 5fr 6fr 3fr auto;
		align-items: start;
		gap: 1rem 2.5rem;
		padding: 1rem 1.25rem 1.25rem;
		border-bottom: 1px solid var(--line);
	}
	.menu fieldset {
		display: grid;
		align-content: start;
		gap: 0 1.5rem;
		min-width: 0;
		margin: 0;
		padding: 0;
		border: 0;
	}
	.menu .two {
		grid-template-columns: 1fr 1fr;
	}
	.menu legend {
		padding: 0 0 0.35rem;
		color: var(--muted);
		font-size: 0.9rem;
	}
	.menu label {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-height: 2.25rem;
		cursor: pointer;
	}
	.menu i {
		flex: none;
		width: 1rem;
		height: 3px;
		border-radius: 2px;
		background: var(--key);
	}
	.reset {
		align-self: end;
	}
	figure {
		margin: 0;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: 6px;
	}
	.box {
		position: relative;
		display: flex;
		/* At least 480 px for the prices; each pane adds its own height. */
		height: calc(clamp(30rem, 64vh, 46rem) + var(--panes) * 9rem);
	}
	.chart {
		flex: 1;
		min-width: 0;
	}
	.loading {
		position: absolute;
		inset: 45% 0 auto;
		text-align: center;
		color: var(--muted);
	}
	.legend {
		position: absolute;
		z-index: 4;
		top: 0.5rem;
		left: 0.75rem;
		display: flex;
		flex-wrap: wrap;
		gap: 0.15rem 1.1rem;
		max-width: calc(100% - 29rem);
		margin: 0;
		padding: 0.25rem 0.6rem;
		border-radius: var(--radius);
		background: color-mix(in srgb, var(--surface) 88%, transparent);
		color: var(--muted);
		font-size: 0.9rem;
		pointer-events: none;
	}
	.legend b {
		color: var(--ink);
		font-weight: 600;
	}
	.rise {
		color: var(--rise-text);
	}
	.fall {
		color: var(--fall-text);
	}
	.bands {
		position: absolute;
		z-index: 3;
		inset: 0 calc(9.5rem + 4.5rem) 0 0;
		overflow: hidden;
		pointer-events: none;
	}
	.bands.wide {
		right: calc(14rem + 9.5rem + 4.5rem);
	}
	.band {
		position: absolute;
		left: 0;
		right: 0;
		background: color-mix(in srgb, var(--c) 9%, transparent);
	}
	.names {
		position: relative;
		flex: 0 0 9.5rem;
		overflow: hidden;
		font-size: 0.85rem;
		line-height: 1.25;
	}
	.tick {
		position: absolute;
		left: 0;
		width: 0.5rem;
		border-top: 2px solid var(--c);
	}
	.label {
		position: absolute;
		left: 0.75rem;
		transform: translateY(-50%);
		padding-left: 0.5rem;
		border-left: 3px solid var(--c);
		white-space: nowrap;
	}
	.label b {
		display: block;
		font-weight: 600;
	}
	.label.pinned {
		border-left-width: 6px;
		font-size: 1.05rem;
	}
	.label.quiet {
		opacity: 0.45;
	}
	.label small {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.ladder {
		position: relative;
		flex: 0 0 14rem;
		border-left: 1px solid var(--line);
		font-size: 0.82rem;
		overflow: hidden;
	}
	.head {
		position: absolute;
		top: 0.5rem;
		left: 0.6rem;
		right: 0.6rem;
		color: var(--muted);
		line-height: 1.35;
	}
	.head i {
		display: inline-block;
		width: 0.65rem;
		height: 0.65rem;
		margin: 0 0.3rem 0 0.4rem;
	}
	.head i:first-of-type {
		margin-left: 0;
	}
	.strike {
		position: absolute;
		left: 0;
		right: 0;
		display: grid;
		grid-template-columns: 3.2rem 1fr 4.2rem;
		align-items: center;
		gap: 0.35rem;
		padding: 0 0.5rem;
		transform: translateY(-50%);
		line-height: 1;
	}
	.price {
		color: var(--muted);
	}
	.count {
		text-align: right;
	}
	.bars {
		display: grid;
		gap: 2px;
	}
	.bars i {
		display: block;
		height: 5px;
		border-radius: 0 2px 2px 0;
	}
	i.calls {
		background: var(--rise);
	}
	/* Puts are hatched, so that the two do not differ by colour alone. */
	i.puts {
		background: repeating-linear-gradient(135deg, var(--fall) 0 2px, transparent 2px 4px);
		outline: 1px solid var(--fall);
		outline-offset: -1px;
	}
	figcaption {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem 1.75rem;
		padding: 0.75rem 1rem;
		border-top: 1px solid var(--line);
		color: var(--muted);
		font-size: 0.9rem;
	}
	figcaption span::before {
		content: '';
		display: inline-block;
		width: 1.1rem;
		margin-right: 0.45rem;
		vertical-align: middle;
		border-top: 2px var(--s, solid) var(--c);
	}
	figcaption .zones::before {
		height: 0.7rem;
		border: 0;
		background: color-mix(in srgb, var(--rise) 25%, transparent);
	}
	figcaption .arrows::before {
		content: '▲';
		width: auto;
		border: 0;
		color: var(--rise-text);
		font-size: 0.75rem;
	}
	figcaption .plain::before {
		content: none;
	}
	@media (max-width: 62rem) {
		.ladder,
		.names,
		.legend .more,
		.toolbar .name,
		.group.candles {
			display: none;
		}
		.bands,
		.bands.wide {
			right: 4.5rem;
		}
		.toolbar {
			gap: 0.6rem;
			padding: 0.6rem;
		}
		.pick {
			display: flex;
		}
		.pick select {
			width: auto;
		}
		.toolbar .seg button {
			padding-inline: 0.6rem;
		}
		.menu {
			grid-template-columns: 1fr;
			padding: 0.75rem;
		}
		.menu .two {
			column-gap: 0.75rem;
		}
		.reset {
			justify-self: start;
		}
		.legend {
			max-width: calc(100% - 5rem);
		}
	}
</style>
