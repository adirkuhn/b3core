<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPrice, formatTime } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { notificationSource } from './describe';

	let { previews }: { previews: Schemas['Notification'][] } = $props();
</script>

{#if previews.length}
	<section class="previews" aria-label={t('signals.previews')}>
		<h2>{t('signals.previews')}</h2>
		<p class="small">{t('signals.previews_intro')}</p>
		<table>
			<thead>
				<tr>
					<th>{t('signals.share')}</th>
					<th>{t('signals.setup')}</th>
					<th>{t('signals.direction')}</th>
					<th class="number">{t('signals.previews_price')}</th>
					<th class="number">{t('signals.level')}</th>
					<th>{t('signals.previews_time')}</th>
				</tr>
			</thead>
			<tbody>
				{#each previews as p (p.id)}
					<tr>
						<th scope="row"><a href="/assets/{encodeURIComponent(p.ticker)}">{p.ticker}</a></th>
						<td>{p.setup ? t(`setup.${p.setup}`) : '–'}</td>
						<td class={p.direction === 'bullish' ? 'gain' : 'loss'}>
							{p.direction === 'bullish' ? '▲' : '▼'}
							{t(`signals.${p.direction ?? 'bullish'}_short`)}
						</td>
						<td class="number">{formatPrice(p.price ?? 0)}</td>
						<td class="number">{formatPrice(p.level ?? 0)}</td>
						<td title={notificationSource(p)}>
							{p.quoted_at ? formatTime(p.quoted_at) : '–'}
							<span class="small">{notificationSource(p)}</span>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</section>
{/if}

<style>
	.previews {
		border-inline-start: 3px dashed currentColor;
		padding-inline-start: 0.75rem;
		margin-block: 1rem;
	}
	td,
	th {
		padding: 0.3rem 0.6rem;
	}
	.small {
		display: block;
	}
</style>
