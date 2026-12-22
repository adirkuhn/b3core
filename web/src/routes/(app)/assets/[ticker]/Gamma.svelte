<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import Info from '#lib/components/Info.svelte';
	import { formatChange, formatCompact, formatDay, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { gammaPlace } from '#lib/market/gamma.ts';

	let { reading, close }: { reading: Schemas['GammaReading']; close: number } = $props();
	const levels = $derived(reading.levels);
	const rows = $derived(
		levels
			? [
					{ key: 'call_wall' as const, price: levels.call_wall },
					...(levels.flip === undefined ? [] : [{ key: 'flip' as const, price: levels.flip }]),
					{ key: 'max_pain' as const, price: levels.max_pain },
					{ key: 'put_wall' as const, price: levels.put_wall }
				]
			: []
	);
</script>

<section aria-labelledby="gamma">
	<h2 id="gamma">
		{t('gamma.title')}
		<Info label={t('page.info', { name: t('gamma.title') })}>{t('gamma.what')}</Info>
	</h2>
	{#if levels}
		<p class="sentence">
			{t(levels.containment ? 'gamma.containment' : 'gamma.acceleration')}
			{t(`gamma.place.${gammaPlace(levels, close)}`)}
		</p>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" role="region" aria-labelledby="gamma" tabindex="0">
			<table>
				<thead>
					<tr>
						<th>{t('gamma.level')}</th>
						<th class="number">{t('gamma.price')}</th>
						<th class="number">{t('gamma.distance')}</th>
					</tr>
				</thead>
				<tbody>
					{#each rows as r (r.key)}
						<tr>
							<th scope="row">
								{t(`gamma.${r.key}`)}
								<Info label={t(`gamma.${r.key}`)}>{t(`gamma.${r.key}.help`)}</Info>
							</th>
							<td class="number">{formatPrice(r.price)}</td>
							<td class="number">{formatChange(r.price / close - 1)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<p class="hint">
			{t('gamma.basis', {
				day: formatDay(reading.date),
				expiry: formatDay(levels.max_pain_expiry),
				net: formatCompact(levels.net)
			})}
		</p>
	{:else}
		<p class="hint">{t('gamma.none')}</p>
	{/if}
</section>

<style>
	section {
		display: grid;
		gap: 1rem;
	}
	.sentence {
		margin: 0;
		max-width: 70ch;
	}
</style>
