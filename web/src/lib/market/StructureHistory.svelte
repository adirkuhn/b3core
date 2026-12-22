<script lang="ts">
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { describeError } from '#lib/api/messages.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatPrice } from '#lib/i18n/format.ts';
	import { plotHistory } from './history.ts';

	type Order = Schemas['StrategyRequest']['legs'][number];
	type Props = { ticker: string; legs: Order[]; height?: number };
	let { ticker, legs, height = 200 }: Props = $props();

	let history = $state<Schemas['StrategyHistory']>();
	let error = $state('');
	let width = $state(640);
	let hover = $state<number>();
	const pad = { top: 12, right: 12, bottom: 24, left: 64 };

	// Loads again a moment after the last change of the legs.
	$effect(() => {
		const body = { legs: legs.map((l) => ({ ...l })) };
		const path = { ticker };
		const timer = setTimeout(async () => {
			try {
				history = await call(
					api.POST('/api/v1/assets/{ticker}/strategies/history', { params: { path }, body })
				);
				error = '';
			} catch (e) {
				history = undefined;
				error = describeError(e);
			}
		}, 400);
		return () => clearTimeout(timer);
	});

	const points = $derived(history?.points ?? []);
	const plot = $derived(plotHistory(points, width - pad.left - pad.right, height - pad.top - pad.bottom));
	const first = $derived(points[0]);
	const last = $derived(points.at(-1));
	const shown = $derived(hover === undefined ? last : points[hover]);
	// The price of a structure is what it costs: a credit is shown as negative.
	const signed = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : formatPrice(n));

	function move(event: PointerEvent) {
		if (!points.length) return;
		const box = (event.currentTarget as SVGElement).getBoundingClientRect();
		const ratio = (event.clientX - box.left - pad.left) / (box.width - pad.left - pad.right);
		hover =
			ratio < -0.02 || ratio > 1.02
				? undefined
				: Math.round(Math.min(1, Math.max(0, ratio)) * (points.length - 1));
	}
</script>

<section class="history">
	<h4>{t('history.title')}</h4>
	{#if error}
		<p class="muted">{error}</p>
	{:else if history && (!first || !last || points.length < 2)}
		<p class="muted">{t('history.empty')}</p>
	{:else if history && first && last}
		<p class="muted">{t('history.explain')}</p>
		<figure bind:clientWidth={width}>
			<svg
				viewBox="0 0 {width} {height}"
				{height}
				role="img"
				aria-label={t('history.label', {
					from: formatDay(first.date),
					first: signed(first.value),
					last: signed(last.value)
				})}
				onpointermove={move}
				onpointerleave={() => (hover = undefined)}
			>
				<g transform="translate({pad.left},{pad.top})">
					<line x1="0" x2={width - pad.left - pad.right} y1={plot.zero} y2={plot.zero} class="zero" />
					<text x="-8" y="4" class="axis">{signed(plot.high)}</text>
					<text x="-8" y={plot.zero + 4} class="axis">{formatPrice(0)}</text>
					{#if plot.low < 0}<text x="-8" y={height - pad.top - pad.bottom + 4} class="axis">
							{signed(plot.low)}
						</text>{/if}
					<text x="0" y={height - pad.top - 6} class="axis start">{formatDay(first.date)}</text>
					<text x={width - pad.left - pad.right} y={height - pad.top - 6} class="axis end">
						{formatDay(last.date)}
					</text>
					<path d={plot.path} class="line" />
					{#if hover !== undefined}
						<line
							x1={plot.xs[hover]}
							x2={plot.xs[hover]}
							y1="0"
							y2={height - pad.top - pad.bottom}
							class="cross"
						/>
						<circle cx={plot.xs[hover]} cy={plot.ys[hover]} r="5" class="dot" />
					{/if}
				</g>
			</svg>
			<figcaption aria-live="polite">
				{#if shown}
					{t('history.at', {
						day: formatDay(shown.date),
						value: signed(shown.value),
						spot: formatPrice(shown.spot)
					})}
				{/if}
			</figcaption>
		</figure>
		<details>
			<summary>{t('history.table')}</summary>
			<table>
				<thead>
					<tr><th>{t('history.day')}</th><th>{t('history.value')}</th><th>{t('history.spot')}</th></tr>
				</thead>
				<tbody>
					{#each points.toReversed() as p (p.date)}
						<tr><td>{formatDay(p.date)}</td><td>{signed(p.value)}</td><td>{formatPrice(p.spot)}</td></tr>
					{/each}
				</tbody>
			</table>
		</details>
	{/if}
</section>

<style>
	.history {
		margin-top: 1.5rem;
	}
	h4 {
		margin: 0 0 0.25rem;
	}
	.muted,
	figcaption {
		color: var(--muted);
	}
	figure {
		margin: 0.5rem 0 0;
		min-width: 0;
	}
	svg {
		display: block;
		width: 100%;
		touch-action: pan-y;
	}
	.zero {
		stroke: var(--muted);
		stroke-dasharray: 2 3;
	}
	.line {
		fill: none;
		stroke: var(--accent);
		stroke-width: 2;
		stroke-linejoin: round;
	}
	.cross {
		stroke: var(--line);
	}
	.dot {
		fill: var(--accent);
		stroke: var(--surface);
		stroke-width: 2;
	}
	.axis {
		fill: var(--muted);
		font-size: 13px;
		text-anchor: end;
	}
	.axis.start {
		text-anchor: start;
	}
	table {
		border-collapse: collapse;
		margin-top: 0.5rem;
	}
	th,
	td {
		padding: 0.25rem 1rem 0.25rem 0;
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	th:first-child,
	td:first-child {
		text-align: left;
	}
	details {
		margin-top: 0.5rem;
	}
	summary {
		cursor: pointer;
	}
</style>
