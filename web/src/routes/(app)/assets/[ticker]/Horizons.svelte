<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import Info from '#lib/components/Info.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatPrice } from '#lib/i18n/format.ts';
	import { levelsFor } from '#lib/market/chart.ts';
	import { agreementText, candleName, figureText, horizonName, trendName } from '#lib/market/explain.ts';

	let { analysis }: { analysis: Schemas['Analysis'] } = $props();
	// The same levels as the chart draws.
	const shared = $derived(levelsFor(analysis.horizons, 'all', analysis.close).filter((l) => l.shared));
	const zone = (z: Schemas['Zone'] | undefined) =>
		z ? (z.low === z.high ? formatPrice(z.low) : `${formatPrice(z.low)} – ${formatPrice(z.high)}`) : '—';

	function lastMark(h: Schemas['HorizonAnalysis']): string {
		if (h.figure) return figureText(h.figure);
		const p = h.patterns.at(-1);
		return p ? `${candleName(p.candle)}, ${formatDay(p.date)}` : t('page.none');
	}
</script>

<section aria-labelledby="horizons">
	<h2 id="horizons">{t('page.horizons')}</h2>
	{#if analysis.horizons.length}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" role="region" aria-labelledby="horizons" tabindex="0">
			<table>
				<thead>
					<tr>
						<th>{t('page.horizon')}</th>
						<th>{t('page.trend')}</th>
						<th class="number">{t('page.average')}</th>
						<th class="number">{t('page.support')}</th>
						<th class="number">{t('page.resistance')}</th>
						<th>{t('page.last_mark')}</th>
					</tr>
				</thead>
				<tbody>
					{#each analysis.horizons as h (h.horizon)}
						<tr>
							<th scope="row">{horizonName(h.horizon)}</th>
							<td class={h.trend}>
								<span aria-hidden="true">{h.trend === 'up' ? '▲' : h.trend === 'down' ? '▼' : '◆'}</span>
								{trendName(h.trend)}
							</td>
							<td class="number">{t(`avg.${h.average.name}`)} {formatPrice(h.average.value)}</td>
							<td class="number">{zone(h.support)}</td>
							<td class="number">{zone(h.resistance)}</td>
							<td class="mark">{lastMark(h)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		{#if analysis.agreement}
			<p class="reading">
				{agreementText(analysis.agreement)}
				{#if shared.length}
					{t('page.shared', {
						levels: shared
							.map((s) => `${formatPrice(s.price)} (${s.horizons.map(horizonName).join(' + ')})`)
							.join(', ')
					})}
				{/if}
				<Info label={t('page.info', { name: t('page.horizons') })}>{t('page.horizons_what')}</Info>
			</p>
		{/if}
	{:else}
		<p class="hint">{t('page.no_horizons')}</p>
	{/if}
</section>

<style>
	section {
		display: grid;
		gap: 1rem;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: 0.65rem 1rem;
		border-bottom: 1px solid var(--line);
		text-align: left;
		vertical-align: top;
	}
	thead th {
		color: var(--muted);
		font-size: 0.9rem;
		font-weight: 500;
	}
	td.number,
	th.number {
		text-align: right;
		white-space: nowrap;
	}
	.up {
		color: var(--rise-text);
		font-weight: 600;
	}
	.down {
		color: var(--fall-text);
		font-weight: 600;
	}
	.mark {
		min-width: 16rem;
	}
	.reading {
		max-width: 70rem;
		font-size: 1.05rem;
	}
	.hint {
		color: var(--muted);
	}
</style>
