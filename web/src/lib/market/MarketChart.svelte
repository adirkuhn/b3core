<script lang="ts">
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
	import { formatChange, formatCompact, formatDay, formatPrice, formatShortDay } from '#lib/i18n/format.ts';
	import {
		levelsFor,
		patternMarks,
		placeLabels,
		visibleBars,
		type HorizonChoice,
		type Interval,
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
	import { movingAverage, type Point } from './series.ts';
	import { mergeRows, type PlacedStrike, type StrikeInterest } from './workspace.ts';

	let {
		ticker,
		daily,
		analysis,
		strikes = [],
		expiry,
		idea
	}: {
		ticker: string;
		daily: Schemas['Bar'][];
		analysis: Schemas['Analysis'];
		strikes?: StrikeInterest[];
		expiry?: string | undefined;
		idea?: Schemas['Levels'] | undefined;
	} = $props();

	type Overlay = 'ema9' | 'ema21' | 'sma20' | 'sma50' | 'sma200' | 'bollinger';
	type Pane = 'volume' | 'rsi' | 'macd' | 'stochastic' | 'adx' | 'obv';
	type Mark = 'patterns' | 'swings' | 'ladder';
	const overlays: { key: Overlay; label: string; color: string; style?: LineStyle }[] = $derived([
		{ key: 'ema9', label: t('ind.ema9'), color: '--average-3' },
		{ key: 'ema21', label: t('ind.ema21'), color: '--average-4' },
		{ key: 'sma20', label: t('ind.sma20'), color: '--average-1' },
		{ key: 'sma50', label: t('ind.sma50'), color: '--average-2' },
		{ key: 'sma200', label: t('ind.sma200'), color: '--ink', style: LineStyle.Dashed },
		{ key: 'bollinger', label: t('ind.bollinger'), color: '--muted', style: LineStyle.Dotted }
	]);
	const panes: { key: Pane; label: string }[] = $derived([
		{ key: 'volume', label: t('ind.volume') },
		{ key: 'rsi', label: t('ind.rsi') },
		{ key: 'macd', label: t('ind.macd') },
		{ key: 'stochastic', label: t('ind.stochastic') },
		{ key: 'adx', label: t('ind.adx') },
		{ key: 'obv', label: t('ind.obv') }
	]);
	const marks: { key: Mark; label: string }[] = $derived([
		{ key: 'patterns', label: t('chart.patterns') },
		{ key: 'swings', label: t('chart.swings') },
		{ key: 'ladder', label: t('chart.ladder') }
	]);

	// The default is quiet: one average and the patterns; everything else is a click away.
	let shown = $state<Record<Overlay | Pane | Mark, boolean>>({
		ema9: false,
		ema21: false,
		sma20: true,
		sma50: false,
		sma200: false,
		bollinger: false,
		volume: false,
		rsi: false,
		macd: false,
		stochastic: false,
		adx: false,
		obv: false,
		patterns: true,
		swings: false,
		ladder: true
	});
	const count = $derived(Object.entries(shown).filter(([k, on]) => on && k !== 'ladder').length);
	const openPanes = $derived(panes.filter((p) => shown[p.key]));

	let interval = $state<Interval>('day');
	let period = $state<Period>('1Y');
	let horizon = $state<HorizonChoice>('all');
	const choices = $derived<HorizonChoice[]>(['all', ...analysis.horizons.map((h) => h.horizon)]);

	// Weeks and months come from the API on demand; days come with the page.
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
	let dark = $state(matchMedia('(prefers-color-scheme: dark)').matches);
	// Small screens have no room for names beside the chart, only for prices on the axis.
	let narrow = $state(matchMedia('(max-width: 62rem)').matches);
	let hovered = $state<string>();
	const legendBar = $derived(bars?.find((b) => b.date === hovered) ?? bars?.at(-1));
	const legendIndex = $derived(legendBar && bars ? bars.indexOf(legendBar) : -1);
	const legendChange = $derived(
		bars && legendIndex > 0 && legendBar
			? legendBar.close / (bars[legendIndex - 1]?.close ?? 1) - 1
			: undefined
	);

	$effect(() => {
		const scheme = matchMedia('(prefers-color-scheme: dark)');
		const size = matchMedia('(max-width: 62rem)');
		const update = () => {
			dark = scheme.matches;
			narrow = size.matches;
		};
		scheme.addEventListener('change', update);
		size.addEventListener('change', update);
		return () => {
			scheme.removeEventListener('change', update);
			size.removeEventListener('change', update);
		};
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

	type Label = { y: number; text: string; note?: string; value: number; color: string };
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
			timeScale: { borderColor: color('--line'), rightOffset: 4 },
			localization: { locale, priceFormatter: formatPrice },
			crosshair: { mode: 0 },
			handleScroll: { mouseWheel: false },
			handleScale: { mouseWheel: false }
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
			lastValueVisible: !narrow || !levels.some((l) => Math.abs(l.price / close - 1) < 0.005)
		});
		candles.setData(
			data.map((b) => ({ time: b.date as Time, open: b.open, high: b.high, low: b.low, close: b.close }))
		);
		const addLine = (points: Point[], c: string, pane = 0, style = LineStyle.Solid, title = '') => {
			const s = chart.addSeries(
				LineSeries,
				{
					color: c,
					lineWidth: 2,
					lineStyle: style,
					priceLineVisible: false,
					lastValueVisible: pane > 0,
					crosshairMarkerVisible: false,
					title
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

		const compact = { type: 'custom' as const, formatter: formatCompact, minMove: 1 };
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
					data.map((b) => ({
						time: b.date as Time,
						value: b.volume,
						color: color(b.close >= b.open ? '--rise' : '--fall')
					}))
				);
				addLine(volumeAverage(data), color('--average-2'), pane, LineStyle.Solid, t('ind.volume'));
			} else if (p.key === 'rsi') {
				const s = addLine(relativeStrength(data), color('--accent'), pane, LineStyle.Solid, 'RSI');
				priceLine(s, 70, '70', color('--muted'));
				priceLine(s, 30, '30', color('--muted'));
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
				addLine(onBalanceVolume(data), color('--accent'), pane, LineStyle.Solid, 'OBV').applyOptions({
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
				lineWidth: l.shared ? 3 : 2,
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
		if (idea) {
			const add = (price: number | undefined, text: string, name: string, style: LineStyle) => {
				if (price === undefined) return;
				const c = color(name);
				candles.createPriceLine({
					price,
					color: c,
					lineWidth: 2,
					lineStyle: style,
					axisLabelVisible: narrow,
					title: ''
				});
				drawn.push({ y: 0, text, value: price, color: c });
			};
			add(idea.entry, t('chart.entry'), '--accent', LineStyle.Solid);
			add(idea.stop_lower ?? idea.stop_upper, t('chart.stop'), '--bad', LineStyle.Dashed);
			add(idea.target_lower ?? idea.target_upper, t('chart.target'), '--rise', LineStyle.Dashed);
		}

		// Trend lines and the figure belong to the bars of their horizon.
		const onScale = (h: Schemas['HorizonAnalysis']) =>
			(h.interval === 'week') === (interval === 'week') && interval !== 'month';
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

		// Every level stays in view.
		const prices = drawn.map((d) => d.value);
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
		const markers: SeriesMarker<Time>[] = [
			...(shown.patterns ? patternMarks(patterns.filter((p) => dates.has(p.date))) : []).map((m) => ({
				time: m.date as Time,
				position: m.bias === 'bearish' ? ('aboveBar' as const) : ('belowBar' as const),
				shape:
					m.bias === 'bearish' ? ('arrowDown' as const) : m.bias ? ('arrowUp' as const) : ('circle' as const),
				color: color(m.bias === 'bearish' ? '--fall' : m.bias ? '--rise' : '--muted'),
				text: m.text
			})),
			...(shown.swings ? pivots.filter((p) => dates.has(p.date)) : []).map((p) => ({
				time: p.date as Time,
				position: p.kind === 'high' ? ('aboveBar' as const) : ('belowBar' as const),
				shape: 'circle' as const,
				size: 0.6,
				color: color('--muted'),
				text: formatPrice(p.price)
			}))
		].toSorted((a, b) => String(a.time).localeCompare(String(b.time)));
		createSeriesMarkers(candles, markers);

		const n = visibleBars(period, interval);
		chart.timeScale().setVisibleLogicalRange({ from: Math.max(0, data.length - n) - 2, to: data.length + 3 });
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
				labels = placeLabels(
					drawn.flatMap((d) => {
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
		return () => {
			cancelAnimationFrame(frame);
			resized.disconnect();
			chart.remove();
		};
	});
</script>

{#snippet levelChoice(id: string)}
	<span class="name" {id}>{t('chart.levels')}</span>
	<div class="seg" role="group" aria-labelledby={id}>
		{#each choices as value (value)}
			<button type="button" aria-pressed={horizon === value} onclick={() => (horizon = value)}>
				{value === 'all' ? t('chart.all') : horizonName(value)}
			</button>
		{/each}
	</div>
{/snippet}

<figure style:--panes={openPanes.length}>
	<div class="toolbar">
		<div class="group">
			<span class="name" id="interval">{t('chart.candles')}</span>
			<div class="seg" role="group" aria-labelledby="interval">
				{#each ['day', 'week', 'month'] as const as value (value)}
					<button type="button" aria-pressed={interval === value} onclick={() => (interval = value)}>
						{t(`chart.${value}`)}
					</button>
				{/each}
			</div>
		</div>
		<div class="group">
			<span class="name" id="period">{t('chart.period')}</span>
			<div class="seg" role="group" aria-labelledby="period">
				{#each ['3M', '6M', '1Y', '2Y'] as const as value (value)}
					<button type="button" aria-pressed={period === value} onclick={() => (period = value)}>
						{value}
					</button>
				{/each}
			</div>
		</div>
		{#if choices.length > 1}<div class="group wide">{@render levelChoice('horizon')}</div>{/if}
		<details class="menu">
			<summary>{t('chart.indicators', { n: count })}</summary>
			<div class="list">
				{#if choices.length > 1}<div class="group small">{@render levelChoice('horizon-small')}</div>{/if}
				<p>{t('chart.on_price')}</p>
				{#each overlays as o (o.key)}
					<label>
						<input type="checkbox" bind:checked={shown[o.key]} /><i style:--key="var({o.color})"></i>{o.label}
					</label>
				{/each}
				<p>{t('chart.in_panes')}</p>
				{#each panes as p (p.key)}
					<label><input type="checkbox" bind:checked={shown[p.key]} />{p.label}</label>
				{/each}
				<p>{t('chart.marks')}</p>
				{#each marks as m (m.key)}
					<label><input type="checkbox" bind:checked={shown[m.key]} />{m.label}</label>
				{/each}
			</div>
		</details>
	</div>
	<div class="box">
		<div class="chart" bind:this={box} role="img" aria-label={t('chart.label', { ticker })}></div>
		{#if !bars}
			<p class="loading">{failed ? '—' : t('chart.loading')}</p>
		{/if}
		{#if legendBar}
			<p class="legend" aria-hidden="true">
				<span><b>{formatDay(legendBar.date)}</b></span>
				<span class="more">{t('chart.open')} <b>{formatPrice(legendBar.open)}</b></span>
				<span class="more">{t('chart.high')} <b>{formatPrice(legendBar.high)}</b></span>
				<span class="more">{t('chart.low')} <b>{formatPrice(legendBar.low)}</b></span>
				<span>
					{t('chart.close')} <b>{formatPrice(legendBar.close)}</b>
					{#if legendChange !== undefined}
						<span class={legendChange < 0 ? 'fall' : 'rise'}>{formatChange(legendChange)}</span>
					{/if}
				</span>
				<span class="more">{t('chart.volume')} <b>R$ {formatCompact(legendBar.volume)}</b></span>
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
				<span class="label" style:top="{label.ly}px" style:--c={label.color}>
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
		{#if analysis.horizons.some((h) => h.line)}
			<span style:--c="var(--ink)" style:--s="dotted">{t('chart.key.trend')}</span>
		{/if}
		{#if shown.patterns}<span class="arrows">{t('chart.key.patterns')}</span>{/if}
		{#if figure}
			<span style:--c="var(--accent)">{t('chart.key.figure', { name: figureName(figure.kind) })}</span>
		{/if}
		{#if idea}<span style:--c="var(--accent)">{t('chart.key.idea')}</span>{/if}
		{#if bars?.[0] && bars.length < visibleBars(period, interval)}
			<span class="plain">{t('chart.since', { day: formatDay(bars[0].date) })}</span>
		{/if}
	</figcaption>
</figure>

<style>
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
	.menu {
		position: relative;
	}
	.group.small {
		display: none;
	}
	.menu summary {
		padding: 0.4rem 0.8rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
		cursor: pointer;
	}
	.menu .list {
		position: absolute;
		z-index: 10;
		top: calc(100% + 0.4rem);
		left: 0;
		display: grid;
		gap: 0.35rem;
		min-width: 17rem;
		padding: 0.75rem 1rem;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: 6px;
		box-shadow: 0 0.5rem 1.5rem rgb(0 0 0 / 0.15);
	}
	.list p {
		margin: 0.4rem 0 0;
		color: var(--muted);
		font-size: 0.85rem;
	}
	.list label {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		cursor: pointer;
	}
	.list i {
		display: inline-block;
		width: 1rem;
		height: 3px;
		border-radius: 2px;
		background: var(--key);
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
		.group.wide,
		.toolbar .name {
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
		.group.small {
			display: flex;
		}
		.toolbar .seg button {
			padding-inline: 0.6rem;
		}
		.menu .list {
			right: 0;
			left: auto;
		}
		.legend {
			max-width: calc(100% - 5rem);
		}
	}
</style>
