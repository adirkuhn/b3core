<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPrice, formatShortDay } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { signedMoney } from './exit.ts';

	let {
		points,
		chosen,
		units,
		day
	}: { points: Schemas['ExitPoint'][]; chosen: number; units: number; day: string } = $props();

	let width = $state(640);
	const height = 200;
	const pad = { top: 14, right: 28, bottom: 26, left: 84 };
	const results = $derived(points.flatMap((p) => [p.profit * units, p.profit_at_expiry * units]));
	const top = $derived(Math.max(...results, 0));
	const bottom = $derived(Math.min(...results, 0));
	const low = $derived(points[0]?.price ?? 0);
	const high = $derived(points.at(-1)?.price ?? 1);
	const x = (price: number) =>
		pad.left + ((price - low) / (high - low || 1)) * (width - pad.left - pad.right);
	const y = (profit: number) =>
		pad.top + ((top - profit) / (top - bottom || 1)) * (height - pad.top - pad.bottom);
	const line = (value: (p: Schemas['ExitPoint']) => number) =>
		points.map((p) => `${x(p.price)},${y(value(p) * units)}`).join(' ');
	const ticks = $derived(Array.from({ length: 4 }, (_, i) => low + ((high - low) * i) / 3));
	const at = $derived(points[chosen]);
</script>

<figure bind:clientWidth={width}>
	<svg viewBox="0 0 {width} {height}" {height} role="img" aria-label={t('exit.chart')}>
		<line x1={pad.left} x2={width - pad.right} y1={y(0)} y2={y(0)} class="zero" />
		{#each new Set([top, 0, bottom]) as amount (amount)}
			<text x={pad.left - 8} y={y(amount) + 4} class="end">{signedMoney(amount)}</text>
		{/each}
		{#each ticks as tick (tick)}
			<text x={x(tick)} y={height - 6} class="middle">{formatPrice(tick)}</text>
		{/each}
		<polyline points={line((p) => p.profit_at_expiry)} class="expiry" />
		<polyline points={line((p) => p.profit)} class="day" />
		{#if at}
			<line x1={x(at.price)} x2={x(at.price)} y1={pad.top} y2={height - pad.bottom} class="cross" />
			<circle cx={x(at.price)} cy={y(at.profit * units)} r="5" />
		{/if}
	</svg>
	<figcaption>
		<span><i class="swatch"></i>{t('exit.on', { day: formatShortDay(day) })}</span>
		<span><i class="swatch dashed"></i>{t('exit.at_expiry')}</span>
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
	}
	text {
		fill: var(--muted);
		font-size: 0.8rem;
	}
	.end {
		text-anchor: end;
	}
	.middle {
		text-anchor: middle;
	}
	.zero {
		stroke: var(--muted);
	}
	polyline {
		fill: none;
		stroke-linejoin: round;
	}
	.day {
		stroke: var(--accent);
		stroke-width: 3;
	}
	.expiry {
		stroke: var(--fall);
		stroke-width: 2;
		stroke-dasharray: 7 5;
	}
	.cross {
		stroke: var(--ink);
	}
	circle {
		fill: var(--accent);
	}
	figcaption,
	figcaption span {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 1.25rem;
		font-size: 0.875rem;
	}
	figcaption span {
		gap: 0.5rem;
	}
	.swatch {
		width: 1.5rem;
		border-top: 3px solid var(--accent);
	}
	.dashed {
		border-top: 2px dashed var(--fall);
	}
</style>
