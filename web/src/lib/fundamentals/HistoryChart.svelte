<script lang="ts">
	type Bar = { key: string; label: string; value: number | undefined; text: string };
	type Props = { bars: Bar[]; label: string };
	let { bars, label }: Props = $props();

	// The drawing is as wide as its box, so that the bars spread over it.
	let width = $state(640);
	const height = 200;
	const top = 22;
	const bottom = 22;
	const known = $derived(bars.map((b) => b.value).filter((v): v is number => v !== undefined));
	const high = $derived(Math.max(0, ...known));
	const low = $derived(Math.min(0, ...known));
	const span = $derived(high - low || 1);
	const y = (v: number) => top + ((high - v) / span) * (height - top - bottom);
	const step = $derived(width / Math.max(bars.length, 1));
	const thick = $derived(Math.max(2, Math.min(48, step * 0.6)));
	// Labels of every period would crowd: a few, the last always among them.
	const every = $derived(Math.ceil(bars.length / 10));
	let hovered = $state<string>();
	const shown = $derived(bars.find((b) => b.key === hovered) ?? bars.findLast((b) => b.value !== undefined));
</script>

<figure bind:clientWidth={width}>
	<svg viewBox="0 0 {width} {height}" role="img" aria-label={label}>
		<line class="base" x1="0" x2={width} y1={y(0)} y2={y(0)} />
		{#each bars as b, i (b.key)}
			<!-- The hit area is the whole column, wider than the bar. -->
			<g
				role="presentation"
				onpointerenter={() => (hovered = b.key)}
				onpointerleave={() => (hovered = undefined)}
			>
				<rect class="hit" x={i * step} y="0" width={step} height={height - bottom} />
				{#if b.value !== undefined}
					<rect
						class={['bar', { negative: b.value < 0, active: shown?.key === b.key }]}
						x={i * step + (step - thick) / 2}
						y={Math.min(y(b.value), y(0))}
						width={thick}
						height={Math.max(1, Math.abs(y(b.value) - y(0)))}
						rx="2"
					/>
				{/if}
			</g>
			{#if (bars.length - 1 - i) % every === 0}
				<text class="tick" x={i * step + step / 2} y={height - 6}>{b.label}</text>
			{/if}
		{/each}
	</svg>
	{#if shown}
		<figcaption aria-live="polite"><span class="muted">{shown.label}</span> <b>{shown.text}</b></figcaption>
	{/if}
</figure>

<style>
	figure {
		display: grid;
		gap: 0.25rem;
		margin: 0;
	}
	svg {
		display: block;
		width: 100%;
		height: 200px;
	}
	.base {
		stroke: var(--line);
	}
	.hit {
		fill: transparent;
	}
	.bar {
		fill: var(--accent);
		opacity: 0.8;
	}
	.bar.negative {
		fill: var(--fall);
	}
	.bar.active {
		opacity: 1;
	}
	.tick {
		fill: var(--muted);
		font-size: 11px;
		text-anchor: middle;
	}
	figcaption {
		min-height: 1.5em;
		font-size: 0.9rem;
	}
	.muted {
		color: var(--muted);
	}
</style>
