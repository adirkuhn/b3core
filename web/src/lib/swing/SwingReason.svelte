<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPercent, formatDecimal, formatPrice, formatShortDay } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { setupHelp, signValue } from './swing.ts';

	let { ticker, idea }: { ticker: string; idea: Schemas['SwingIdea'] } = $props();
	const id = $props.id();
	const up = $derived(idea.direction === 'bullish');
	const odds = $derived(idea.odds);
</script>

<section aria-label={t('swing.reason_of', { ticker })}>
	<div>
		<p>{setupHelp(idea.setup, idea.direction)}</p>
		<p>
			{t(up ? 'swing.enter_above' : 'swing.enter_below', {
				price: formatPrice(idea.entry),
				day: formatShortDay(idea.valid_until)
			})}
			{t(
				idea.projected ? 'swing.target_projected' : up ? 'swing.target_resistance' : 'swing.target_support',
				{
					price: formatPrice(idea.target)
				}
			)}
		</p>
		<p>
			{t(up ? 'swing.give_up_below' : 'swing.give_up_above', { price: formatPrice(idea.stop) })}
		</p>
		<p>
			{#if odds.rate === undefined || odds.average === undefined}
				{t('swing.odds_small', { cases: odds.cases })}
			{:else}
				{t('swing.odds', { cases: odds.cases, average: formatDecimal(odds.average) })}
			{/if}
			{#if odds.own_cases}
				{t('swing.odds_own', { ticker, wins: odds.own_wins, cases: odds.own_cases })}
			{/if}
			{#if odds.to_target}{t('swing.to_target', { sessions: odds.to_target })}{/if}
			{t('swing.past')}
		</p>
		<p class="hint">
			{t('swing.loss', { loss: formatPercent(idea.loss) })}
			{#if !up}{t('swing.short_help')}{/if}
		</p>
	</div>
	<div>
		<h3 id="{id}-signs">{t('swing.signs')}</h3>
		<table aria-labelledby="{id}-signs">
			<thead>
				<tr>
					<th scope="col">{t('reason.sign')}</th>
					<th scope="col">{t('reason.now')}</th>
					<th scope="col">{t('reason.agrees')}</th>
				</tr>
			</thead>
			<tbody>
				{#each idea.signs as s (s.name)}
					<tr>
						<th scope="row">{t(`swing.sign.${s.name}`)}</th>
						<td>{signValue(s, idea.direction)}</td>
						<td class={{ no: !s.agrees }}><strong>{t(s.agrees ? 'reason.yes' : 'reason.no')}</strong></td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</section>

<style>
	section {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr));
		gap: 1rem 2rem;
		max-width: 70rem;
	}
	section > div {
		display: grid;
		align-content: start;
		gap: 0.6rem;
		min-width: 0;
	}
	h3 {
		margin: 0;
		font-size: 1rem;
	}
	th,
	td {
		padding: 0.4rem 0.5rem 0.4rem 0;
	}
	th[scope='row'] {
		color: inherit;
		font-weight: 400;
		white-space: normal;
	}
	.no {
		color: var(--fall-text);
	}
</style>
