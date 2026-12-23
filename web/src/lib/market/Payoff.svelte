<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatMoney, formatPrice } from '#lib/i18n/format.ts';
	import { curveAt, curveWithin, payoffPoints, priceRange, profitAt, type PayoffPoint } from './payoff.ts';

	type Mark = { price: number; label: string; kind?: 'target' | 'stop' | 'danger' };
	type Props = {
		legs: Schemas['Leg'][];
		spot: number;
		marks?: Mark[];
		height?: number;
		/** The result sent by the server when legs expire later, in reais. */
		curve?: PayoffPoint[] | undefined;
	};
	let { legs, spot, marks = [], height = 260, curve }: Props = $props();

	const id = $props.id();
	let width = $state(640);
	let hover = $state<number>();
	const pad = { top: 16, right: 16, bottom: 28, left: 76 };
	const range = $derived(
		priceRange(
			legs,
			spot,
			marks.map((m) => m.price)
		)
	);
	const points = $derived(curve ? curveWithin(curve, range) : payoffPoints(legs, range));
	const profits = $derived(points.map((p) => p.profit));
	const top = $derived(Math.max(...profits, 0));
	const bottom = $derived(Math.min(...profits, 0));
	const span = $derived(top - bottom || 1);
	const x = (price: number) =>
		pad.left + ((price - range[0]) / (range[1] - range[0])) * (width - pad.left - pad.right);
	const y = (profit: number) => pad.top + ((top - profit) / span) * (height - pad.top - pad.bottom);
	const line = $derived(points.map((p) => `${x(p.price)},${y(p.profit)}`).join(' '));
	const area = $derived(`${x(range[0])},${y(0)} ${line} ${x(range[1])},${y(0)}`);
	const ticks = $derived(Array.from({ length: 5 }, (_, i) => range[0] + ((range[1] - range[0]) * i) / 4));
	const hovered = $derived(hover === undefined ? 0 : curve ? curveAt(curve, hover) : profitAt(legs, hover));
	const shown = $derived(marks.filter((m) => m.price > range[0] && m.price < range[1]));

	function move(event: PointerEvent) {
		const box = (event.currentTarget as SVGElement).getBoundingClientRect();
		const ratio = (event.clientX - box.left - pad.left) / (box.width - pad.left - pad.right);
		hover = ratio < 0 || ratio > 1 ? undefined : range[0] + ratio * (range[1] - range[0]);
	}
	const signed = (n: number) => (n < 0 ? `−${formatMoney(-n)}` : formatMoney(n));
</script>

<figure bind:clientWidth={width}>
	<svg
		viewBox="0 0 {width} {height}"
		{height}
		role="img"
		aria-label={t('payoff.label', { low: signed(bottom), high: signed(top) })}
		onpointermove={move}
		onpointerleave={() => (hover = undefined)}
	>
		<defs>
			<clipPath id="{id}-above"><rect x="0" y="0" {width} height={y(0)} /></clipPath>
			<clipPath id="{id}-below"><rect x="0" y={y(0)} {width} height={height - y(0)} /></clipPath>
		</defs>
		<polygon points={area} class="gain" clip-path="url(#{id}-above)" />
		<polygon points={area} class="loss" clip-path="url(#{id}-below)" />
		<line x1={pad.left} x2={width - pad.right} y1={y(0)} y2={y(0)} class="zero" />
		<text x={pad.left - 8} y={y(top) + 4} class="axis end">{signed(top)}</text>
		{#if bottom < 0}<text x={pad.left - 8} y={y(bottom) + 4} class="axis end">{signed(bottom)}</text>{/if}
		<text x={pad.left - 8} y={y(0) + 4} class="axis end">{formatMoney(0)}</text>
		{#each ticks as tick (tick)}
			<text x={x(tick)} y={height - 8} class="axis middle">{formatPrice(tick)}</text>
		{/each}
		<polyline points={line} class="result" />
		<line x1={x(spot)} x2={x(spot)} y1={pad.top} y2={height - pad.bottom} class="spot" />
		{#each shown as mark (mark.label)}
			<line
				x1={x(mark.price)}
				x2={x(mark.price)}
				y1={pad.top}
				y2={height - pad.bottom}
				class={['mark', mark.kind]}
			/>
		{/each}
		{#if hover !== undefined}
			<line x1={x(hover)} x2={x(hover)} y1={pad.top} y2={height - pad.bottom} class="cross" />
			<circle cx={x(hover)} cy={y(hovered)} r="5" class={hovered < 0 ? 'dot loss-dot' : 'dot'} />
		{/if}
	</svg>
	<ul class="key">
		<li><span class="swatch now"></span>{t('payoff.now', { price: formatPrice(spot) })}</li>
		{#each shown as mark (mark.label)}<li><span class={['swatch', mark.kind]}></span>{mark.label}</li>{/each}
	</ul>
	<figcaption aria-live="polite">
		{#if hover !== undefined}
			{t('payoff.at', { price: formatPrice(hover), result: signed(hovered) })}
		{:else}
			{t('payoff.hint')}
		{/if}
	</figcaption>
</figure>

<style>
	figure {
		margin: 0;
		min-width: 0;
	}
	svg {
		display: block;
		width: 100%;
		touch-action: pan-y;
	}
	.gain {
		fill: color-mix(in srgb, var(--rise) 16%, transparent);
	}
	.loss {
		fill: color-mix(in srgb, var(--fall) 16%, transparent);
	}
	.zero {
		stroke: var(--muted);
		stroke-width: 1;
	}
	.result {
		fill: none;
		stroke: var(--ink);
		stroke-width: 2;
		stroke-linejoin: round;
	}
	.spot {
		stroke: var(--accent);
		stroke-width: 1.5;
	}
	.mark {
		stroke: var(--muted);
		stroke-dasharray: 2 3;
	}
	/* Long dashes against dots, so that the two do not differ by colour alone. */
	.mark.target {
		stroke: var(--rise);
		stroke-width: 2;
		stroke-dasharray: 8 4;
	}
	.mark.stop {
		stroke: var(--bad);
		stroke-width: 2;
		stroke-dasharray: 2 4;
	}
	/* Solid and thick: the valley is neither a target nor a stop. */
	.mark.danger {
		stroke: var(--fall);
		stroke-width: 3;
		stroke-dasharray: none;
	}
	.cross {
		stroke: var(--line);
	}
	.dot {
		fill: var(--rise);
		stroke: var(--surface);
		stroke-width: 2;
	}
	.loss-dot {
		fill: var(--fall);
	}
	.axis {
		fill: var(--muted);
		font-size: 13px;
	}
	.end {
		text-anchor: end;
	}
	.middle {
		text-anchor: middle;
	}
	.key {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1.25rem;
		margin: 0.25rem 0;
		padding: 0;
		list-style: none;
		color: var(--muted);
		font-size: 0.9rem;
	}
	.swatch {
		display: inline-block;
		width: 1.25rem;
		margin-right: 0.4rem;
		vertical-align: middle;
		border-top: 2px dotted var(--muted);
	}
	.swatch.target {
		border-top: 2px dashed var(--rise);
	}
	.swatch.stop {
		border-top: 2px dotted var(--bad);
	}
	.swatch.danger {
		border-top: 3px solid var(--fall);
	}
	.swatch.now {
		border-top: 2px solid var(--accent);
	}
	figcaption {
		min-height: 1.5rem;
		color: var(--muted);
	}
</style>
