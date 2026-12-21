<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { formatMoney, formatShare, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { structureName } from '#lib/market/format.ts';
	import Trade from './Trade.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const tabs = $derived([
		{ href: '/journal', label: t('journal.all'), value: undefined },
		{ href: '/journal?state=open', label: t('journal.open'), value: 'open' },
		{ href: '/journal?state=closed', label: t('journal.closed'), value: 'closed' }
	]);
</script>

<svelte:head><title>{t('common.journal')} | b3core</title></svelte:head>

<h1>{t('common.journal')}</h1>
<p>
	{t('journal.summary', {
		executed: formatWhole(data.summary.executed),
		ignored: formatWhole(data.summary.ignored)
	})}
</p>
{#if data.summary.results.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={t('journal.results_by_structure')} tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('journal.structure')}</th><th class="number">{t('journal.closed_trades')}</th><th
						class="number"
					>
						{t('journal.won')}
					</th>
					<th class="number">{t('journal.result_before_costs')}</th>
				</tr>
			</thead>
			<tbody>
				{#each data.summary.results as result (result.structure)}
					<tr>
						<td>{structureName(result.structure)}</td>
						<td class="number">{formatWhole(result.trades)}</td>
						<td class="number">{formatShare(result.wins / result.trades)}</td>
						<td class="number">{formatMoney(result.profit)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{/if}
<h2>{t('journal.trades')}</h2>
<Tabs label={t('journal.state')} {tabs} current={data.state} />
{#each data.page.items as trade (trade.id)}
	<Trade {trade} />
{:else}
	<p>{t('journal.no_trades')} <a href="/suggestions">{t('journal.suggestion')}</a>.</p>
{/each}
<Pager next={data.page.next_cursor} />
