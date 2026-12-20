<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import { formatDay, formatMoney, formatPercent, formatPrice } from '#lib/market/format.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Market | b3core</title></svelte:head>

<h1>Market</h1>
<form class="row" role="search">
	<div class="field">
		<label for="search">Ticker or company</label>
		<input id="search" name="search" type="search" maxlength="50" value={data.search} />
	</div>
	<button type="submit">Search</button>
</form>
{#if data.page.items.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label="Assets" tabindex="0">
		<table>
			<thead>
				<tr>
					<th>Ticker</th><th>Name</th><th>Session</th><th class="number">Close</th><th class="number">
						Turnover
					</th>
					<th class="number">Implied volatility</th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as asset (asset.ticker)}
					<tr>
						<td><a href="/assets/{asset.ticker}">{asset.ticker}</a></td>
						<td>{asset.name} {asset.class}</td>
						<td>{formatDay(asset.last_bar.date)}</td>
						<td class="number">{formatPrice(asset.last_bar.close)}</td>
						<td class="number">{formatMoney(asset.last_bar.volume)}</td>
						<td class="number">
							{asset.last_bar.volatility === undefined ? '' : formatPercent(asset.last_bar.volatility)}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else if data.search}
	<p>No asset matches "{data.search}". Try the start of its ticker or a part of the company name.</p>
{:else}
	<p>No prices have been imported yet. A platform admin can run the history job on the jobs page.</p>
{/if}
<Pager next={data.page.next_cursor} first="First page" following="Next page" />
