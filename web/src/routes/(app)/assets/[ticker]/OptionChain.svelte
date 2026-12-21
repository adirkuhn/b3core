<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatPercent, formatPrice, formatWhole } from '#lib/i18n/format.ts';
	import { chainRows, spotRow } from '#lib/market/series.ts';

	let { options, spot }: { options: Schemas['OptionQuote'][]; spot: number } = $props();
	const rows = $derived(chainRows(options));
	const at = $derived(spotRow(rows, spot));
	let box = $state<HTMLDivElement>();
	let marker = $state<HTMLTableCellElement>();

	// Opens at the price, where most trading happens, and not at the lowest strike.
	$effect(() => {
		void rows;
		if (!box || !marker) return;
		const row = marker.parentElement as HTMLTableRowElement;
		box.scrollTop = row.offsetTop - box.clientHeight / 2;
		box.scrollLeft = marker.offsetLeft + marker.offsetWidth / 2 - box.clientWidth / 2;
	});
	const formatDelta = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : formatPrice(n));
</script>

{#snippet side(option: Schemas['OptionQuote'] | undefined, itm: boolean)}
	<td class={{ itm }}>{option?.ticker ?? '—'}</td>
	<td class={['number', { itm }]}>{option ? formatPrice(option.close) : '—'}</td>
	<td class={['number', { itm }]}>{option?.bid === undefined ? '—' : formatPrice(option.bid)}</td>
	<td class={['number', { itm }]}>{option?.ask === undefined ? '—' : formatPrice(option.ask)}</td>
	<td class={['number', { itm }]}>
		{option?.open_interest === undefined ? '—' : formatWhole(option.open_interest)}
	</td>
	<td class={['number', { itm }]}>
		{option?.volatility === undefined ? '—' : formatPercent(option.volatility)}
	</td>
	<td class={['number', { itm }]}>
		{option?.reference_volatility === undefined ? '—' : formatPercent(option.reference_volatility)}
	</td>
	<td class={['number', { itm }]}>{option?.greeks ? formatDelta(option.greeks.delta) : '—'}</td>
{/snippet}

{#snippet price()}
	<tr class="spot">
		<td colspan="8"></td>
		<th scope="row" class="number" bind:this={marker}>
			<span class="reader">{t('chain.price')}</span>{formatPrice(spot)}
		</th>
		<td colspan="8">{t('chain.price')}</td>
	</tr>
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
<div class="scroll" bind:this={box} role="region" aria-label={t('chain.label')} tabindex="0">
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
			{#each rows as row, i (`${row.call?.ticker}${row.put?.ticker}`)}
				{#if i === at}{@render price()}{/if}
				<tr>
					{@render side(row.call, row.strike < spot)}
					<th scope="row" class="number strike">{formatPrice(row.strike)}</th>
					{@render side(row.put, row.strike > spot)}
				</tr>
			{/each}
			{#if at === rows.length}{@render price()}{/if}
		</tbody>
	</table>
</div>

<style>
	.scroll {
		position: relative;
		max-height: 34rem;
	}
	thead {
		position: sticky;
		z-index: 1;
		top: 0;
		background: var(--surface);
		box-shadow: 0 1px 0 var(--line);
	}
	th,
	td {
		padding: 0.45rem 0.7rem;
		white-space: nowrap;
	}
	.itm {
		background: var(--good-tint);
	}
	.strike,
	thead th:nth-child(9),
	thead tr:first-child th:nth-child(2) {
		background: var(--band);
		color: var(--ink);
	}
	.spot > * {
		padding-block: 0.3rem;
		background: var(--accent);
		color: var(--on-accent);
		font-weight: 600;
	}
</style>
