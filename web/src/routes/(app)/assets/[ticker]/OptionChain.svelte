<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatPercent, formatPrice, formatTime, formatWhole } from '#lib/i18n/format.ts';
	import { chainRows, spotRow } from '#lib/market/series.ts';
	import type { LiveFamily } from '#lib/realtime/family.svelte.ts';
	import { cellsOf, illiquid, type Cells } from '#lib/realtime/live.ts';

	let {
		options,
		spot,
		family,
		valued,
		spreads
	}: {
		options: Schemas['OptionQuote'][];
		spot: number;
		family?: LiveFamily;
		/** The options valued at the live spot, whose IV and delta replace those of the close. */
		valued?: Map<string, Schemas['LiveOption']>;
		/** The spreads over the minutes kept, told on the ticker and marked when thin. */
		spreads?: Map<string, Schemas['SpreadStat']>;
	} = $props();
	// The options of the chain that Profit sent lately, and the time of the latest.
	const live = $derived.by(() => {
		const sent = options.map((o) => family?.get(o.ticker)).filter((q) => q !== undefined);
		const latest = sent
			.map((q) => q.quoted_at)
			.sort()
			.at(-1);
		return { count: sent.length, latest };
	});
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
	{@render cellsRow(
		option,
		option && cellsOf(option, family?.get(option.ticker)),
		option && valued?.get(option.ticker),
		itm,
		!!option && !!family?.moved.has(option.ticker)
	)}
{/snippet}

{#snippet cellsRow(
	option: Schemas['OptionQuote'] | undefined,
	cells: Cells | undefined,
	value: Schemas['LiveOption'] | undefined,
	itm: boolean,
	moved: boolean
)}
	{@render quoted(option, cells, itm, cells?.live ?? false, moved)}
	<td class={['number', { itm }]}>
		{option?.open_interest === undefined ? '—' : formatWhole(option.open_interest)}
	</td>
	<td class={['number', { itm, live: !!value }]}>
		{#if value}{formatPercent(value.volatility)}{:else}
			{option?.volatility === undefined ? '—' : formatPercent(option.volatility)}{/if}
	</td>
	<td class={['number', { itm }]}>
		{option?.reference_volatility === undefined ? '—' : formatPercent(option.reference_volatility)}
	</td>
	<td class={['number', { itm, live: !!value }]}>
		{#if value}{formatDelta(value.greeks.delta)}{:else}
			{option?.greeks ? formatDelta(option.greeks.delta) : '—'}{/if}
	</td>
{/snippet}

{#snippet quoted(
	option: Schemas['OptionQuote'] | undefined,
	cells: Cells | undefined,
	itm: boolean,
	live: boolean,
	moved: boolean
)}
	<td class={{ itm, thin: illiquid(option && spreads?.get(option.ticker)) }}>
		{option?.ticker ?? '—'}{#if option && spreads?.get(option.ticker)?.median !== undefined}<span
				class="spread"
			>
				{t('live.spread', { value: formatPercent(spreads?.get(option.ticker)?.median ?? 0) })}
			</span>{/if}{#if cells?.at}<span class="reader">
				{t('chain.live_at', { time: formatTime(cells.at) })}
			</span>{/if}
	</td>
	<td class={['number', { itm, live, moved }]}>{cells ? formatPrice(cells.last) : '—'}</td>
	<td class={['number', { itm, live, moved }]}>{cells?.bid === undefined ? '—' : formatPrice(cells.bid)}</td>
	<td class={['number', { itm, live, moved }]}>{cells?.ask === undefined ? '—' : formatPrice(cells.ask)}</td>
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
{#if live.latest}
	<p class="hint" aria-live="polite">
		{t('chain.live', { count: live.count, time: formatTime(live.latest) })}
	</p>
{/if}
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
	.live {
		color: var(--ink);
		font-weight: 600;
	}
	.spread {
		display: block;
		font-size: 0.75rem;
		color: var(--muted);
	}
	.thin .spread {
		color: var(--fall-text);
	}
	.moved {
		animation: moved 1.5s ease-out;
	}
	@keyframes moved {
		from {
			background: var(--band);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.moved {
			animation: none;
		}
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
