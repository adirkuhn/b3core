<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Confirm from '#lib/components/Confirm.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import { formatChange, formatDay, formatMoney, formatPrice, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { split, totals } from '#lib/portfolio/portfolio.ts';
	import Upload from './Upload.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const action = new Action();
	const groups = $derived(split(data.portfolio.holdings));
	const sum = $derived(totals(data.portfolio.holdings));
	const kinds = {
		trades: 'portfolio.kind_trades',
		movements: 'portfolio.kind_movements'
	} as const satisfies Record<Schemas['PortfolioFileKind'], string>;
	const signed = (n: number) => (n > 0 ? '+' : '') + formatMoney(n);

	function remove(id: string) {
		return action.run(async () => {
			await call(api.DELETE('/api/v1/portfolio/imports/{id}', { params: { path: { id } } }));
			await invalidateAll();
		}, t('portfolio.deleted'));
	}
</script>

<svelte:head><title>{t('portfolio.title')} | b3core</title></svelte:head>

<h1>{t('portfolio.title')}</h1>
<p class="intro">{t('portfolio.intro')}</p>
<Upload />

<h2>{t('portfolio.held')}</h2>
<p class="intro small">{t('portfolio.rule')}</p>
{#if groups.held.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={t('portfolio.held')} tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('portfolio.ticker')}</th>
					<th class="number">{t('portfolio.quantity')}</th>
					<th class="number">{t('portfolio.average')}</th>
					<th class="number">{t('portfolio.cost')}</th>
					<th class="number">{t('portfolio.last_close')}</th>
					<th class="number">{t('portfolio.market_value')}</th>
					<th class="number">{t('portfolio.open')}</th>
					<th class="number">{t('portfolio.realised')}</th>
					<th class="number">{t('portfolio.income')}</th>
				</tr>
			</thead>
			<tbody>
				{#each groups.held as h (h.ticker)}
					<tr>
						<th scope="row">
							<a href="/portfolio/{h.ticker}">{h.ticker}</a>
							{#if h.first_buy}<span class="small">
									{t('portfolio.since', { day: formatDay(h.first_buy) })}
								</span>{/if}
							{#if h.incomplete}<span class="warn small">{t('portfolio.incomplete')}</span>{/if}
						</th>
						<td class="number">{formatWhole(h.quantity)}</td>
						<td class="number">{formatPrice(h.average_price)}</td>
						<td class="number">{formatMoney(h.cost)}</td>
						<td class="number">
							{#if h.last_price !== undefined && h.last_day}
								{formatPrice(h.last_price)}
								<span class="small">{t('portfolio.delayed', { day: formatDay(h.last_day) })}</span>
							{:else}–{/if}
						</td>
						<td class="number">{h.market_value === undefined ? '–' : formatMoney(h.market_value)}</td>
						<td class={['number', { gain: (h.open_profit ?? 0) > 0, loss: (h.open_profit ?? 0) < 0 }]}>
							{#if h.open_profit !== undefined}
								{signed(h.open_profit)}
								<span class="small">{formatChange(h.open_profit / h.cost)}</span>
							{:else}–{/if}
						</td>
						<td class="number">{signed(h.realised_profit)}</td>
						<td class="number">{formatMoney(h.income)}</td>
					</tr>
				{/each}
			</tbody>
			<tfoot>
				<tr>
					<th scope="row">{t('portfolio.total')}</th>
					<td></td>
					<td></td>
					<td class="number">{formatMoney(sum.cost)}</td>
					<td></td>
					<td class="number">{formatMoney(sum.marketValue)}</td>
					<td class="number">{signed(sum.openProfit)}</td>
					<td class="number">{signed(sum.realised)}</td>
					<td class="number">{formatMoney(sum.income)}</td>
				</tr>
			</tfoot>
		</table>
	</div>
{:else}
	<p>{t('portfolio.empty')}</p>
{/if}

{#if groups.sold.length}
	<h2>{t('portfolio.sold')}</h2>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={t('portfolio.sold')} tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('portfolio.ticker')}</th>
					<th class="number">{t('portfolio.realised')}</th>
					<th class="number">{t('portfolio.income')}</th>
				</tr>
			</thead>
			<tbody>
				{#each groups.sold as h (h.ticker)}
					<tr>
						<th scope="row">
							<a href="/portfolio/{h.ticker}">{h.ticker}</a>
							{#if h.incomplete}<span class="warn small">{t('portfolio.incomplete')}</span>{/if}
						</th>
						<td class="number">{signed(h.realised_profit)}</td>
						<td class="number">{formatMoney(h.income)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{/if}

<h2>{t('portfolio.imports')}</h2>
<Notice error={action.error} done={action.done} />
<ul class="imports">
	{#each data.imports.items as i (i.id)}
		<li>
			<span>
				<strong>{i.file_name}</strong>
				<span class="small">
					{#if i.first_day && i.last_day}
						{t('portfolio.import_line', {
							kind: t(kinds[i.kind]),
							first: formatDay(i.first_day),
							last: formatDay(i.last_day),
							added: formatWhole(i.added),
							rows: formatWhole(i.rows)
						})}
					{:else}
						{t('portfolio.import_empty_line', { kind: t(kinds[i.kind]) })}
					{/if}
				</span>
			</span>
			<Confirm
				label={t('portfolio.delete')}
				question={t('portfolio.delete_question')}
				confirm={t('portfolio.delete')}
				busy={action.busy}
				onconfirm={() => remove(i.id)}
			/>
		</li>
	{/each}
</ul>
<Pager next={data.imports.next_cursor} />
<p class="intro small">{t('portfolio.not_advice')}</p>

<style>
	.intro {
		max-width: 70ch;
	}
	.small {
		display: block;
		color: var(--muted);
		font-size: 0.85rem;
		font-weight: normal;
	}
	.warn {
		color: var(--bad);
	}
	.gain {
		color: var(--accent);
	}
	.loss {
		color: var(--bad);
	}
	tfoot th,
	tfoot td {
		font-weight: 600;
	}
	.imports {
		list-style: none;
		padding: 0;
		display: grid;
		gap: 0.75rem;
	}
	.imports li {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0.5rem;
		align-items: center;
		border-bottom: 1px solid var(--line);
		padding-bottom: 0.5rem;
	}
</style>
