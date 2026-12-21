<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatPercent, formatPrice, formatWhole } from '#lib/i18n/format.ts';
	import { chainRows } from '#lib/market/series.ts';

	let { options, spot }: { options: Schemas['OptionQuote'][]; spot: number } = $props();
	const rows = $derived(chainRows(options));
	const formatDelta = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : formatPrice(n));
</script>

{#snippet side(option: Schemas['OptionQuote'] | undefined, itm: boolean)}
	<td class={{ itm }}>{option?.ticker ?? ''}</td>
	<td class={['number', { itm }]}>{option ? formatPrice(option.close) : ''}</td>
	<td class={['number', { itm }]}>{option?.bid === undefined ? '' : formatPrice(option.bid)}</td>
	<td class={['number', { itm }]}>{option?.ask === undefined ? '' : formatPrice(option.ask)}</td>
	<td class={['number', { itm }]}>
		{option?.open_interest === undefined ? '' : formatWhole(option.open_interest)}
	</td>
	<td class={['number', { itm }]}>
		{option?.volatility === undefined ? '' : formatPercent(option.volatility)}
	</td>
	<td class={['number', { itm }]}>
		{option?.reference_volatility === undefined ? '' : formatPercent(option.reference_volatility)}
	</td>
	<td class={['number', { itm }]}>{option?.greeks ? formatDelta(option.greeks.delta) : ''}</td>
{/snippet}

{#snippet heads()}
	<th>{t('chain.ticker')}</th><th class="number">{t('chain.last')}</th><th class="number">
		{t('chain.bid')}
	</th>
	<th class="number">{t('chain.ask')}</th><th class="number">{t('chain.open')}</th><th class="number">
		{t('chain.iv')}
	</th>
	<th class="number">{t('chain.b3_iv')}</th><th class="number">{t('chain.delta')}</th>
{/snippet}

<p class="hint">{t('chain.hint')}</p>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={t('chain.label')} tabindex="0">
	<table>
		<thead>
			<tr>
				<th colspan="8" scope="colgroup">{t('chain.calls')}</th><th class="number">{t('chain.strike')}</th><th
					colspan="8"
					scope="colgroup"
				>
					{t('chain.puts')}
				</th>
			</tr>
			<tr>{@render heads()}<th></th>{@render heads()}</tr>
		</thead>
		<tbody>
			{#each rows as row (`${row.call?.ticker}${row.put?.ticker}`)}
				<tr>
					{@render side(row.call, row.strike < spot)}
					<th scope="row" class="number strike">{formatPrice(row.strike)}</th>
					{@render side(row.put, row.strike > spot)}
				</tr>
			{/each}
		</tbody>
	</table>
</div>

<style>
	.scroll {
		max-height: 34rem;
	}
	thead {
		position: sticky;
		top: 0;
		background: var(--surface);
	}
	th,
	td {
		padding: 0.3rem 0.6rem;
	}
	.itm {
		background: var(--good-tint);
	}
	.strike {
		color: var(--ink);
	}
</style>
