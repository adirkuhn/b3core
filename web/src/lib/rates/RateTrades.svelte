<script lang="ts">
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatCompactMoney, formatDay, formatPercent, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	type Sort = 'per_year' | 'return' | 'protection' | 'liquidity' | 'expiry';
	let { ticker }: { ticker: string } = $props();
	const action = new Action();
	let sort = $state<Sort>('per_year');
	let least = $state('');
	let list = $state<Schemas['RateTrades']>();
	let more = $state<string>();

	const columns: { sort?: Sort; label: () => string }[] = [
		{ label: () => t('rates.call') },
		{ sort: 'expiry', label: () => t('rates.expiry') },
		{ label: () => t('rates.strike') },
		{ label: () => t('rates.premium') },
		{ label: () => t('rates.cost') },
		{ sort: 'return', label: () => t('rates.return') },
		{ sort: 'per_year', label: () => t('rates.per_year') },
		{ label: () => t('rates.cdi') },
		{ sort: 'protection', label: () => t('rates.protection') },
		{ label: () => t('rates.extrinsic') },
		{ sort: 'liquidity', label: () => t('rates.liquidity') }
	];

	function query(cursor?: string) {
		const percent = Number(least.replace(',', '.'));
		return {
			sort,
			limit: 100,
			...(least.trim() && Number.isFinite(percent) ? { min_return: percent / 100 } : {}),
			...(cursor ? { cursor } : {})
		};
	}

	function load(cursor?: string) {
		return action.run(async () => {
			const page = await call(
				api.GET('/api/v1/assets/{ticker}/rate-trades', {
					params: { path: { ticker }, query: query(cursor) }
				})
			);
			list = cursor && list ? { ...page, items: [...list.items, ...page.items] } : page;
			more = page.next_cursor;
		});
	}

	$effect(() => {
		void ticker;
		void sort;
		load();
	});

	function filter(event: SubmitEvent) {
		event.preventDefault();
		return load();
	}
</script>

<section class="rates" aria-labelledby="rates-title">
	<h2 id="rates-title">{t('rates.title')}</h2>
	<p class="hint">{t('rates.explain')}</p>
	<form class="row" onsubmit={filter}>
		<div class="field">
			<label for="least">{t('rates.least')}</label>
			<input id="least" inputmode="decimal" placeholder="0" bind:value={least} />
		</div>
		<button type="submit" disabled={action.busy}>{t('rates.filter')}</button>
	</form>
	<Notice error={action.error} />
	{#if list}
		<p class="hint">
			{t('rates.source', { day: formatDay(list.date), spot: formatPrice(list.spot), total: list.total })}
		</p>
		{#if list.items.length === 0}
			<p>{t('rates.none')}</p>
		{:else}
			<div class="scroll">
				<table>
					<thead>
						<tr>
							{#each columns as column (column.label())}
								<th scope="col" aria-sort={column.sort === sort ? 'descending' : undefined}>
									{#if column.sort}
										<button
											type="button"
											class={{ chosen: column.sort === sort }}
											onclick={() => (sort = column.sort ?? sort)}
										>
											{column.label()}
										</button>
									{:else}
										{column.label()}
									{/if}
								</th>
							{/each}
						</tr>
					</thead>
					<tbody>
						{#each list.items as r (r.ticker)}
							<tr class={{ below: r.below_cdi }}>
								<th scope="row">{r.ticker}</th>
								<td>{formatDay(r.expiry)} <small>{t('rates.sessions', { n: r.sessions })}</small></td>
								<td>{formatPrice(r.strike)}</td>
								<td>
									{formatPrice(r.premium)}
									{#if r.bid !== undefined || r.ask !== undefined}
										<small>
											{t('rates.book', {
												bid: r.bid === undefined ? '—' : formatPrice(r.bid),
												ask: r.ask === undefined ? '—' : formatPrice(r.ask)
											})}
										</small>
									{/if}
								</td>
								<td>{formatPrice(r.cost)}</td>
								<td>{formatPercent(r.return)}</td>
								<td>{r.per_year === undefined ? '—' : formatPercent(r.per_year)}</td>
								<td>
									{#if r.below_cdi}<span class="tag">{t('rates.below_cdi')}</span>{:else}{t(
											'rates.cdi_share',
											{
												share: formatPercent(r.cdi_share)
											}
										)}{/if}
								</td>
								<td>{formatPercent(r.protection)}</td>
								<td>{formatPrice(r.extrinsic)}</td>
								<td>{formatCompactMoney(r.volume)} <small>{t('rates.trades', { n: r.trades })}</small></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
			{#if more}
				<button type="button" disabled={action.busy} onclick={() => load(more)}>{t('rates.more')}</button>
			{/if}
		{/if}
	{/if}
</section>

<style>
	.rates {
		display: grid;
		gap: 0.75rem;
	}
	.hint {
		color: var(--muted);
		max-width: 75ch;
	}
	.scroll {
		overflow-x: auto;
	}
	table {
		border-collapse: collapse;
		font-variant-numeric: tabular-nums;
	}
	th,
	td {
		padding: 0.4rem 0.6rem;
		text-align: right;
		white-space: nowrap;
		border-bottom: 1px solid var(--line);
	}
	th[scope='row'],
	thead th:first-child {
		text-align: left;
	}
	thead button {
		border: 0;
		background: none;
		padding: 0;
		font: inherit;
		font-weight: 600;
		text-decoration: underline dotted;
		cursor: pointer;
	}
	thead button.chosen {
		text-decoration: underline;
	}
	small {
		display: block;
		color: var(--muted);
	}
	tr.below {
		color: var(--muted);
	}
	.tag {
		padding: 0 0.4rem;
		border: 1px solid var(--muted);
		border-radius: 4px;
	}
</style>
