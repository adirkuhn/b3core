<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { formatMoney, formatShare, structures } from '#lib/market/format.ts';
	import Trade from './Trade.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const tabs = [
		{ href: '/journal', label: 'All', value: undefined },
		{ href: '/journal?state=open', label: 'Open', value: 'open' },
		{ href: '/journal?state=closed', label: 'Closed', value: 'closed' }
	];
</script>

<svelte:head><title>Journal | b3core</title></svelte:head>

<h1>Journal</h1>
<p>You executed {data.summary.executed} and ignored {data.summary.ignored} suggestions.</p>
{#if data.summary.results.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label="Results by structure" tabindex="0">
		<table>
			<thead>
				<tr>
					<th>Structure</th><th class="number">Closed trades</th><th class="number">Won</th>
					<th class="number">Result before costs</th>
				</tr>
			</thead>
			<tbody>
				{#each data.summary.results as result (result.structure)}
					<tr>
						<td>{structures[result.structure]}</td>
						<td class="number">{result.trades}</td>
						<td class="number">{formatShare(result.wins / result.trades)}</td>
						<td class="number">{formatMoney(result.profit)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{/if}
<h2>Trades</h2>
<Tabs label="State" {tabs} current={data.state} />
{#each data.page.items as trade (trade.id)}
	<Trade {trade} />
{:else}
	<p>No trades here. Record one from a <a href="/suggestions">suggestion</a>.</p>
{/each}
<Pager next={data.page.next_cursor} />
