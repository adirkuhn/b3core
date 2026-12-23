<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import Pager from '#lib/components/Pager.svelte';
	import { formatCompactMoney, formatDay, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import CriterionValue from '#lib/screener/CriterionValue.svelte';
	import ScoreBadge from '#lib/screener/ScoreBadge.svelte';
	import { criteria, fromQuery, toQuery, type Filters } from '#lib/screener/screener.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const th = $derived(data.page.thresholds);
	let filters: Filters = $state(fromQuery(page.url.searchParams));
	// The form follows the address, also after the reset link or going back.
	afterNavigate(() => (filters = fromQuery(page.url.searchParams)));
	// Placeholders show the values in force, in the units of the form.
	const shown = (n: number, unit: number) => String(Number((n / unit).toPrecision(12)));

	function screen(event: SubmitEvent) {
		event.preventDefault();
		const query = toQuery(filters).toString();
		return goto(query ? `?${query}` : page.url.pathname, { reset: false });
	}
</script>

<svelte:head><title>{t('screener.title')} | b3core</title></svelte:head>

<h1>{t('screener.title')}</h1>
<p class="intro">{t('screener.intro')}</p>

<form onsubmit={screen} aria-label={t('screener.filters')}>
	<label class="sector">
		{t('screener.sector')}
		<select bind:value={filters.sector}>
			<option value="">{t('screener.all_sectors')}</option>
			{#each data.page.sectors as s (s)}<option value={s}>{s}</option>{/each}
			{#if filters.sector && !data.page.sectors.includes(filters.sector)}
				<option value={filters.sector}>{filters.sector}</option>
			{/if}
		</select>
	</label>
	<label>
		{t('screener.min_liquidity')}
		<input inputmode="decimal" bind:value={filters.minLiquidity} placeholder={shown(th.min_liquidity, 1e6)} />
	</label>
	<label>
		{t('screener.min_dividend_yield')}
		<input
			inputmode="decimal"
			bind:value={filters.minDividendYield}
			placeholder={shown(th.min_dividend_yield, 0.01)}
		/>
	</label>
	<label>
		{t('screener.min_price_earnings')}
		<input
			inputmode="decimal"
			bind:value={filters.minPriceEarnings}
			placeholder={shown(th.min_price_earnings, 1)}
		/>
	</label>
	<label>
		{t('screener.max_price_earnings')}
		<input
			inputmode="decimal"
			bind:value={filters.maxPriceEarnings}
			placeholder={shown(th.max_price_earnings, 1)}
		/>
	</label>
	<label>
		{t('screener.min_return_on_equity')}
		<input
			inputmode="decimal"
			bind:value={filters.minReturnOnEquity}
			placeholder={shown(th.min_return_on_equity, 0.01)}
		/>
	</label>
	<label>
		{t('screener.min_net_margin')}
		<input
			inputmode="decimal"
			bind:value={filters.minNetMargin}
			placeholder={shown(th.min_net_margin, 0.01)}
		/>
	</label>
	<label>
		{t('screener.max_net_debt')}
		<input
			inputmode="decimal"
			bind:value={filters.maxNetDebt}
			placeholder={shown(th.max_net_debt_to_ebitda, 1)}
		/>
	</label>
	<div class="actions">
		<button type="submit">{t('screener.apply')}</button>
		{#if page.url.search}<a href={page.url.pathname}>{t('screener.reset')}</a>{/if}
	</div>
	<p class="hint">{t('screener.thresholds', { sessions: th.liquidity_sessions })}</p>
</form>

{#if data.page.items.length}
	<p class="hint">{t('screener.count', { n: data.page.total })}</p>
	<table>
		<thead>
			<tr>
				<th class="number">{t('screener.position')}</th>
				<th>{t('screener.share')}</th>
				<th class="number">{t('screener.close')}</th>
				<th>{t('screener.score')}</th>
				{#each criteria as c (c)}<th class="number">{t(`screener.criterion_${c}`)}</th>{/each}
				<th class="number">{t('screener.rank')}</th>
			</tr>
		</thead>
		<tbody>
			{#each data.page.items as row (row.ticker)}
				<tr>
					<td class="number position">{row.position}</td>
					<th scope="row">
						<a href="/screener/{row.ticker}">{row.ticker}</a>
						<small>{row.company.name}</small>
						<small>{row.company.sector}</small>
					</th>
					<td class="number" data-label={t('screener.close')}>
						{formatPrice(row.close)}
						<small>{t('screener.delayed', { day: formatDay(row.close_day) })}</small>
						<small>{t('screener.traded', { amount: formatCompactMoney(row.liquidity) })}</small>
					</td>
					<td data-label={t('screener.score')}><ScoreBadge evaluation={row.evaluation} /></td>
					{#each criteria as c (c)}
						<td class="number" data-label={t(`screener.criterion_${c}`)}>
							<CriterionValue criterion={c} result={row.evaluation.criteria[c]} />
						</td>
					{/each}
					<td class="number" data-label={t('screener.rank')}>{t('screener.rank_sum', { rank: row.rank })}</td>
				</tr>
			{/each}
		</tbody>
	</table>
	<Pager next={data.page.next_cursor} />
{:else if data.page.sectors.length || page.url.search}
	<p>{t('screener.empty')}</p>
{:else}
	<p>{t('screener.no_data')}</p>
{/if}
<p class="intro hint">{t('screener.not_advice')}</p>

<style>
	.intro {
		max-width: 70ch;
	}
	.hint,
	small {
		color: var(--muted);
		font-size: 0.85rem;
	}
	small {
		display: block;
		font-weight: normal;
	}
	form {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
		gap: 0.75rem 1rem;
		align-items: end;
		margin-bottom: 1.5rem;
	}
	label {
		display: grid;
		gap: 0.25rem;
		font-size: 0.9rem;
	}
	.sector {
		grid-column: span 2;
	}
	.actions {
		display: flex;
		gap: 1rem;
		align-items: center;
	}
	form .hint {
		grid-column: 1 / -1;
		margin: 0;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: 0.45rem 0.6rem;
		text-align: left;
		font-weight: normal;
		vertical-align: top;
		border-bottom: 1px solid var(--line);
	}
	thead th {
		color: var(--muted);
		font-size: 0.85rem;
	}
	th[scope='row'] a {
		font-weight: 600;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.position {
		color: var(--muted);
	}
	/* Twelve columns do not fit a phone: each share becomes a card. */
	@media (max-width: 64rem) {
		.sector {
			grid-column: auto;
		}
		thead {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		tr {
			display: grid;
			grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
			gap: 0.5rem 1rem;
			padding: 0.75rem 0;
			border-bottom: 1px solid var(--line);
		}
		th,
		td,
		.number {
			border: 0;
			padding: 0;
			text-align: left;
		}
		.position {
			display: none;
		}
		th[scope='row'] {
			grid-column: 1 / -1;
		}
		td[data-label]::before {
			content: attr(data-label);
			display: block;
			color: var(--muted);
			font-size: 0.8rem;
		}
	}
</style>
