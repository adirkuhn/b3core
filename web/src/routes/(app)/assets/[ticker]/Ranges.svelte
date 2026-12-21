<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import Info from '#lib/components/Info.svelte';
	import { formatChange, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	let { analysis, ranges }: { analysis: Schemas['Analysis']; ranges: Schemas['PriceRange'][] } = $props();
	const close = $derived(analysis.close);
</script>

<section aria-labelledby="ranges">
	<h2 id="ranges">
		{t('ranges.title')}
		<Info label={t('page.info', { name: t('ranges.title') })}>{t('ranges.what')}</Info>
	</h2>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-labelledby="ranges" tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('ranges.period')}</th>
					<th class="number">{t('ranges.low')}</th>
					<th class="number">{t('ranges.from_low')}</th>
					<th class="number">{t('ranges.high')}</th>
					<th class="number">{t('ranges.to_high')}</th>
				</tr>
			</thead>
			<tbody>
				{#each ranges as r (r.sessions)}
					<tr>
						<th scope="row">{t('ranges.sessions', { n: r.sessions })}</th>
						<td class="number">{formatPrice(r.low)}</td>
						<td class="number">{r.low > 0 ? formatChange(close / r.low - 1) : '—'}</td>
						<td class="number">{formatPrice(r.high)}</td>
						<td class="number">{formatChange(r.high / close - 1)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	{#if ranges.length < 4}
		<p class="hint">{t('ranges.short', { ticker: analysis.ticker, n: analysis.sessions })}</p>
	{/if}
</section>

<style>
	section {
		display: grid;
		gap: 1rem;
	}
</style>
