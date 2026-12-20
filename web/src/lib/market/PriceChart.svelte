<script lang="ts">
	import {
		CandlestickSeries,
		ColorType,
		createChart,
		LineSeries,
		LineStyle,
		type AutoscaleInfoProvider,
		type IChartApi,
		type ISeriesApi
	} from 'lightweight-charts';
	import type { Schemas } from '#lib/api/client.ts';
	import { formatDay, formatPrice } from './format.ts';
	import { levelLines, movingAverage } from './series.ts';
	import { mergeRows, type PlacedStrike, type StrikeInterest } from './workspace.ts';

	let {
		bars,
		levels,
		strikes = []
	}: {
		bars: Schemas['Bar'][];
		levels?: Schemas['Levels'] | undefined;
		strikes?: StrikeInterest[];
	} = $props();

	// Open interest beside the chart, at the height of each strike.
	let placed = $state<PlacedStrike[]>([]);
	let place = $state.raw<() => void>();
	const most = $derived(Math.max(1, ...placed.map((s) => Math.max(s.calls, s.puts))));
	const compact = new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 });

	const averages = [
		{ length: 20, color: '--average-1' },
		{ length: 50, color: '--average-2' }
	];
	let box: HTMLDivElement;
	let dark = $state(matchMedia('(prefers-color-scheme: dark)').matches);
	let hovered = $state<string>();
	const shown = $derived(bars.find((b) => b.date === hovered) ?? bars.at(-1));
	// A removed chart must not be touched again.
	let candles = $state.raw<{ series: ISeriesApi<'Candlestick'>; removed: boolean }>();

	$effect(() => {
		const query = matchMedia('(prefers-color-scheme: dark)');
		const update = () => (dark = query.matches);
		query.addEventListener('change', update);
		return () => query.removeEventListener('change', update);
	});

	// The canvas cannot use CSS variables, so this resolves them.
	function color(name: string): string {
		const probe = document.createElement('span');
		probe.style.color = `var(${name})`;
		box.append(probe);
		const value = getComputedStyle(probe).color;
		probe.remove();
		return value;
	}

	$effect(() => {
		void dark; // Draws again with the other colours.
		const chart: IChartApi = createChart(box, {
			autoSize: true,
			layout: {
				background: { type: ColorType.Solid, color: color('--surface') },
				textColor: color('--muted'),
				fontFamily: getComputedStyle(box).fontFamily
			},
			grid: { vertLines: { visible: false }, horzLines: { color: color('--line') } },
			rightPriceScale: { borderVisible: false },
			timeScale: { borderColor: color('--line') },
			handleScroll: { mouseWheel: false },
			handleScale: { mouseWheel: false }
		});
		// Rising candles are hollow, so that the direction does not depend on colour.
		const series = chart.addSeries(CandlestickSeries, {
			upColor: color('--surface'),
			borderUpColor: color('--rise'),
			wickUpColor: color('--rise'),
			downColor: color('--fall'),
			borderDownColor: color('--fall'),
			wickDownColor: color('--fall')
		});
		series.setData(
			bars.map((b) => ({ time: b.date, open: b.open, high: b.high, low: b.low, close: b.close }))
		);
		for (const average of averages) {
			chart
				.addSeries(LineSeries, {
					color: color(average.color),
					lineWidth: 2,
					priceLineVisible: false,
					lastValueVisible: false
				})
				.setData(movingAverage(bars, average.length));
		}
		chart.timeScale().setVisibleLogicalRange({ from: bars.length - 120, to: bars.length + 3 });
		const drawn = { series, removed: false };
		candles = drawn;
		chart.subscribeCrosshairMove(({ time }) => (hovered = time?.toString()));
		// The price scale follows the visible range, so the strikes move with it.
		let frame = 0;
		const placeNow = () => {
			cancelAnimationFrame(frame);
			frame = requestAnimationFrame(() => {
				const height = box.clientHeight;
				placed = mergeRows(
					strikes.flatMap((s) => {
						const y = series.priceToCoordinate(s.strike);
						return y === null || y < 0 || y > height ? [] : [{ ...s, y }];
					}),
					14
				);
			});
		};
		chart.timeScale().subscribeVisibleLogicalRangeChange(placeNow);
		const resized = new ResizeObserver(placeNow);
		resized.observe(box);
		place = placeNow;
		return () => {
			drawn.removed = true;
			cancelAnimationFrame(frame);
			resized.disconnect();
			chart.remove();
		};
	});

	$effect(() => {
		void strikes; // Another expiry has other strikes.
		place?.();
	});

	$effect(() => {
		if (!candles || candles.removed || !levels) return;
		const drawn = candles;
		const { series } = drawn;
		const colors = { entry: color('--ink'), stop: color('--bad'), target: color('--accent') };
		const lines = levelLines(levels).map(({ price, title, kind }) =>
			series.createPriceLine({
				price,
				title,
				color: colors[kind],
				lineWidth: 2,
				lineStyle: kind === 'entry' ? LineStyle.Solid : LineStyle.Dashed,
				axisLabelVisible: true
			})
		);
		// Keeps the levels in view, even outside the range of the candles.
		const prices = lines.map((line) => line.options().price);
		const provider: AutoscaleInfoProvider = (original) => {
			const info = original();
			if (!info?.priceRange) return info;
			const { minValue, maxValue } = info.priceRange;
			return {
				...info,
				priceRange: { minValue: Math.min(minValue, ...prices), maxValue: Math.max(maxValue, ...prices) }
			};
		};
		series.applyOptions({ autoscaleInfoProvider: provider });
		return () => {
			if (drawn.removed) return;
			lines.forEach((line) => series.removePriceLine(line));
			series.applyOptions({ autoscaleInfoProvider: null });
		};
	});
</script>

<figure>
	<figcaption>
		{#if shown}
			<span>{formatDay(shown.date)}</span>
			<span><b>{formatPrice(shown.open)}</b> open</span>
			<span><b>{formatPrice(shown.high)}</b> high</span>
			<span><b>{formatPrice(shown.low)}</b> low</span>
			<span><b>{formatPrice(shown.close)}</b> close</span>
		{/if}
		{#each averages as { length, color: name } (length)}
			<span class="key" style:--key="var({name})">{length}-day average</span>
		{/each}
	</figcaption>
	<div class="pane">
		<div
			class="chart"
			bind:this={box}
			role="img"
			aria-label="Daily prices. The history table below has the same values."
		></div>
		{#if strikes.length}
			<!-- The option table has the same numbers as text. -->
			<div class="ladder" aria-hidden="true">
				<span class="ladder-key"><i class="calls"></i>calls <i class="puts"></i>puts open</span>
				{#each placed as s (s.strike)}
					<div class="strike" style:top="{s.y}px">
						<span class="price">{formatPrice(s.strike)}</span>
						<span class="bars">
							<i class="calls" style:width="{(s.calls / most) * 100}%"></i>
							<i class="puts" style:width="{(s.puts / most) * 100}%"></i>
						</span>
						<span class="count">{compact.format(s.calls + s.puts)}</span>
					</div>
				{/each}
			</div>
		{/if}
	</div>
</figure>

<style>
	figure {
		margin: 0;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: var(--radius);
	}
	figcaption {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1.25rem;
		padding: 0.6rem 0.75rem;
		color: var(--muted);
	}
	b {
		color: var(--ink);
	}
	.key::before {
		content: '';
		display: inline-block;
		width: 1rem;
		margin-right: 0.4rem;
		vertical-align: middle;
		border-top: 2px solid var(--key);
	}
	.pane {
		display: flex;
	}
	.chart {
		flex: 1;
		min-width: 0;
		height: var(--chart-height, clamp(18rem, 55vh, 32rem));
	}
	.ladder {
		position: relative;
		flex: 0 0 12rem;
		border-left: 1px solid var(--line);
		font-size: 0.75rem;
		overflow: hidden;
	}
	.ladder-key {
		position: absolute;
		bottom: 0.4rem;
		left: 0.5rem;
		color: var(--muted);
	}
	.ladder-key i {
		display: inline-block;
		width: 0.6rem;
		height: 0.6rem;
		margin: 0 0.25rem 0 0.4rem;
	}
	.strike {
		position: absolute;
		left: 0;
		right: 0;
		display: grid;
		grid-template-columns: 3.2rem 1fr 2.6rem;
		align-items: center;
		gap: 0.3rem;
		padding: 0 0.4rem;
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
		gap: 1px;
	}
	.bars i {
		display: block;
		height: 4px;
		border-radius: 0 2px 2px 0;
	}
	i.calls {
		background: var(--rise);
	}
	/* Puts are hatched, so that the two do not differ by colour alone. */
	i.puts {
		background: repeating-linear-gradient(135deg, var(--fall) 0 2px, transparent 2px 3px);
	}
	@media (max-width: 45rem) {
		.ladder {
			display: none;
		}
	}
</style>
