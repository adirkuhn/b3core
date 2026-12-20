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

	let { bars, levels }: { bars: Schemas['Bar'][]; levels?: Schemas['Levels'] | undefined } = $props();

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
		return () => {
			drawn.removed = true;
			chart.remove();
		};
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
	<div
		class="chart"
		bind:this={box}
		role="img"
		aria-label="Daily prices. The history table below has the same values."
	></div>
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
	.chart {
		height: clamp(18rem, 55vh, 32rem);
	}
</style>
