<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPercent, formatPrice, formatWhole } from '#lib/market/format.ts';
	import { chainRows } from '#lib/market/series.ts';

	let { options, spot }: { options: Schemas['OptionQuote'][]; spot: number } = $props();
	const rows = $derived(chainRows(options));
</script>

{#snippet side(option: Schemas['OptionQuote'] | undefined, itm: boolean)}
	<td class={{ itm }}>{option?.ticker ?? ''}</td>
	<td class={['number', { itm }]}>{option ? formatPrice(option.close) : ''}</td>
	<td class={['number', { itm }]}>{option ? formatWhole(option.trades) : ''}</td>
	<td class={['number', { itm }]}>
		{option?.volatility === undefined ? '' : formatPercent(option.volatility)}
	</td>
	<td class={['number', { itm }]}>{option?.greeks?.delta.toFixed(2) ?? ''}</td>
	<td class={['number', { itm }]}>{option?.greeks?.theta.toFixed(3) ?? ''}</td>
	<td class={['number', { itm }]}>{option?.greeks?.vega.toFixed(3) ?? ''}</td>
{/snippet}

{#snippet heads()}
	<th>Ticker</th><th class="number">Last</th><th class="number">Trades</th><th class="number">IV</th>
	<th class="number">Delta</th><th class="number">Theta</th><th class="number">Vega</th>
{/snippet}

<p class="hint">Shaded options are in the money. Theta is per session and vega per percentage point.</p>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label="Option chain" tabindex="0">
	<table>
		<thead>
			<tr>
				<th colspan="7" scope="colgroup">Calls</th><th class="number">Strike</th><th
					colspan="7"
					scope="colgroup"
				>
					Puts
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
