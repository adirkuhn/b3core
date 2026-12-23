<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import Pager from '#lib/components/Pager.svelte';
	import { formatDay, formatMoney, formatPrice, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const kinds = {
		buy: 'portfolio.kind_buy',
		sell: 'portfolio.kind_sell',
		split: 'portfolio.kind_split',
		reverse_split: 'portfolio.kind_reverse_split',
		bonus: 'portfolio.kind_bonus',
		dividend: 'portfolio.kind_dividend',
		interest_on_equity: 'portfolio.kind_interest_on_equity',
		income: 'portfolio.kind_income'
	} as const satisfies Record<Schemas['PortfolioMovementKind'], string>;
	const pays = (m: Schemas['PortfolioMovement']) =>
		m.kind === 'dividend' || m.kind === 'interest_on_equity' || m.kind === 'income';
</script>

<svelte:head><title>{t('portfolio.movements', { ticker: data.ticker })} | b3core</title></svelte:head>

<p><a href="/portfolio">{t('portfolio.back')}</a></p>
<h1>{t('portfolio.movements', { ticker: data.ticker })}</h1>
{#if data.page.items.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div
		class="scroll"
		role="region"
		aria-label={t('portfolio.movements', { ticker: data.ticker })}
		tabindex="0"
	>
		<table>
			<thead>
				<tr>
					<th>{t('portfolio.date')}</th>
					<th>{t('portfolio.movement')}</th>
					<th class="number">{t('portfolio.quantity')}</th>
					<th class="number">{t('portfolio.price')}</th>
					<th class="number">{t('portfolio.value')}</th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as m (m.id)}
					<tr>
						<td class="day">{formatDay(m.date)}</td>
						<td>{t(kinds[m.kind])}</td>
						<td class="number">{pays(m) ? '–' : formatWhole(m.quantity)}</td>
						<td class="number">
							{m.kind === 'buy' || m.kind === 'sell' || m.kind === 'bonus' ? formatPrice(m.price) : '–'}
						</td>
						<td class="number">
							{pays(m)
								? formatMoney(m.value)
								: m.kind === 'buy' || m.kind === 'sell'
									? formatMoney(m.quantity * m.price)
									: '–'}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else}
	<p>{t('portfolio.no_movements')}</p>
{/if}
<Pager next={data.page.next_cursor} />

<style>
	.day {
		white-space: nowrap;
	}
</style>
