<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import {
		formatChange,
		formatDecimal,
		formatPrice,
		formatShare,
		formatShortDay,
		formatWhole
	} from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import SwingReason from './SwingReason.svelte';
	import { missingText, setupLabel } from './swing.ts';

	let { items, label }: { items: Schemas['SwingItem'][]; label: string } = $props();
	let open = $state<string>();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={label} tabindex="0">
	<table>
		<thead>
			<tr>
				<th scope="col">{t('ideas.asset')}</th>
				<th scope="col">{t('swing.reason')}</th>
				<th scope="col" class="number">{t('swing.entry')}</th>
				<th scope="col" class="number">{t('swing.stop')}</th>
				<th scope="col" class="number">{t('swing.target')}</th>
				<th scope="col" class="number">{t('swing.profit')}</th>
				<th scope="col" class="number">{t('swing.reward_risk')}</th>
				<th scope="col" class="number">{t('swing.chance')}</th>
			</tr>
		</thead>
		<tbody>
			{#each items as item (item.ticker)}
				{@render row(item)}
			{/each}
		</tbody>
	</table>
</div>

{#snippet row(item: Schemas['SwingItem'])}
	<tr>
		<th scope="row">
			<a href="/assets/{encodeURIComponent(item.ticker)}">{item.ticker}</a>
			{#if item.close !== undefined}<small>{formatPrice(item.close)}</small>{/if}
		</th>
		{#if item.idea}
			{@render plan(item.ticker, item.idea, item.idea.direction === 'bullish')}
		{:else if item.missing}
			<td colspan="7" class="hint wide">{t('swing.none')} {missingText(item.missing)}</td>
		{/if}
	</tr>
	{#if item.idea && open === item.ticker}
		<tr class="details">
			<td colspan="8"><SwingReason ticker={item.ticker} idea={item.idea} /></td>
		</tr>
	{/if}
{/snippet}

{#snippet plan(ticker: string, idea: Schemas['SwingIdea'], up: boolean)}
	<td class="why">
		<strong class={up ? 'gain' : 'loss'}>{up ? '▲' : '▼'} {t(up ? 'swing.buy' : 'swing.sell')}</strong>
		{setupLabel(idea.setup, idea.direction)}
		<button
			type="button"
			class="link"
			aria-expanded={open === ticker}
			onclick={() => (open = open === ticker ? undefined : ticker)}
		>
			{t(open === ticker ? 'reason.hide' : 'reason.show')}
		</button>
	</td>
	<td class="number" data-label={t('swing.entry')}>
		{formatPrice(idea.entry)}
		<small>{t('swing.until', { day: formatShortDay(idea.valid_until) })}</small>
	</td>
	<td class="number" data-label={t('swing.stop')}>
		{formatPrice(idea.stop)}<small>{formatChange(-idea.loss)}</small>
	</td>
	<td class="number" data-label={t('swing.target')}>{formatPrice(idea.target)}</td>
	<td class="number gain" data-label={t('swing.profit')}>{formatChange(idea.gain)}</td>
	<td class="number" data-label={t('swing.reward_risk')}>1 : {formatDecimal(idea.reward_risk)}</td>
	<td class="number" data-label={t('swing.chance')}>
		{#if idea.odds.rate === undefined}
			{t('swing.small')}
		{:else}
			<strong>{formatShare(idea.odds.rate)}</strong>
		{/if}
		<small>{t('swing.cases', { cases: formatWhole(idea.odds.cases) })}</small>
	</td>
{/snippet}

<style>
	th,
	td {
		padding: 0.55rem 0.7rem;
	}
	small {
		display: block;
		color: var(--muted);
		font-weight: 400;
		font-size: 0.875rem;
	}
	.why {
		min-width: 14rem;
	}
	.why strong {
		display: block;
	}
	.link {
		min-height: 0;
		padding: 0 0.25rem;
		border: 0;
		background: none;
		color: var(--accent);
		text-decoration: underline;
	}
	.details > td {
		background: var(--paper);
	}
	/* A narrow screen has no room for the columns: each share becomes a block
	   with the name of each number above it. */
	@media (max-width: 48rem) {
		table,
		tbody {
			display: block;
		}
		thead {
			display: none;
		}
		tr {
			display: grid;
			grid-template-columns: repeat(3, 1fr);
			padding: 0.5rem 0;
		}
		th[scope='row'],
		.why,
		.wide,
		.details > td {
			grid-column: 1 / -1;
			min-width: 0;
		}
		.details {
			padding: 0;
		}
		.number {
			text-align: left;
		}
		.number::before {
			content: attr(data-label);
			display: block;
			color: var(--muted);
			font-size: 0.875rem;
			font-weight: 400;
		}
	}
</style>
