<script lang="ts">
	import OddsSort from './OddsSort.svelte';
	import HistoryBacktest from '#lib/backtest/HistoryBacktest.svelte';
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatNet, formatPrice, formatShare, structureName } from './format.ts';
	import { engineStructures, isEngineStructure } from './ideas.ts';
	import { customKeys } from './strategies.svelte.ts';

	type Props = {
		page: Schemas['MarketIdeaPage'];
		structure: Schemas['EngineStructure'] | undefined;
		sort?: 'theoretical' | 'chart';
	};
	let { page, structure, sort = 'theoretical' }: Props = $props();

	const day = $derived(page.items[0]?.date);
	const sorted = $derived(
		[...engineStructures, ...customKeys()].toSorted((a, b) =>
			structureName(a).localeCompare(structureName(b))
		)
	);
</script>

<section class="market" aria-labelledby="market-title">
	<h2 id="market-title">{t('ideas.market_today')}</h2>
	<p class="muted">
		{#if day}{t('ideas.market_intro', { day: formatDay(day), total: page.total })}{/if}
		{t('ideas.market_own')}
	</p>
	<form method="GET" action="/suggestions">
		<input type="hidden" name="view" value="market" />
		<label for="idea-structure">{t('ideas.structure')}</label>
		<select
			id="idea-structure"
			name="structure"
			value={structure ?? ''}
			onchange={(e) => e.currentTarget.form?.requestSubmit()}
		>
			<option value="">{t('ideas.any_structure')}</option>
			{#each sorted as s (s)}
				<option value={s}>{structureName(s)}</option>
			{/each}
		</select>
		<OddsSort id="idea-sort" name="sort" value={sort} options={['theoretical', 'chart']} />
		<noscript><button type="submit">{t('ideas.filter')}</button></noscript>
	</form>
	{#if page.items.length}
		<div class="scroll">
			<table>
				<thead>
					<tr>
						<th scope="col">{t('ideas.asset')}</th>
						<th scope="col">{t('ideas.structure')}</th>
						<th scope="col">{t('ideas.regime')}</th>
						<th scope="col">{t('ideas.expiry')}</th>
						<th scope="col">{t('ideas.cost')}</th>
						<th scope="col">{t('ideas.max_profit')}</th>
						<th scope="col">{t('ideas.max_loss')}</th>
						<th scope="col">{t('ideas.prob_chart')}</th>
						<th scope="col">{t('ideas.prob_theoretical')}</th>
						<th scope="col"><span class="reader">{t('history_backtest.run')}</span></th>
					</tr>
				</thead>
				<tbody>
					{#each page.items as idea (idea.underlying + idea.structure)}
						<tr>
							<th scope="row">
								<a href="/assets/{encodeURIComponent(idea.underlying)}">{idea.underlying}</a>
							</th>
							<td>{structureName(idea.structure)}</td>
							<td>{t(`regime.${idea.regime}`)}</td>
							<td>{formatDay(idea.expiry)}</td>
							<td>{formatNet(idea.cost)}</td>
							<td>{idea.max_profit === undefined ? t('ideas.unlimited') : formatPrice(idea.max_profit)}</td>
							<td>{idea.max_loss === undefined ? t('ideas.unlimited') : formatPrice(idea.max_loss)}</td>
							<td>{formatShare(idea.prob_chart)}</td>
							<td>{formatShare(idea.prob_theoretical)}</td>
							<td>
								{#if isEngineStructure(idea.structure)}
									<HistoryBacktest ticker={idea.underlying} structure={idea.structure} />
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{:else}
		<p>{t('ideas.market_empty')}</p>
	{/if}
</section>

<style>
	.market {
		margin-top: 1rem;
		min-width: 0;
		max-width: 100%;
	}
	h2 {
		margin: 0 0 0.25rem;
	}
	.muted {
		color: var(--muted);
		max-width: 70ch;
	}
	form {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
		margin: 1rem 0;
	}
	.scroll {
		overflow-x: auto;
	}
	table {
		border-collapse: collapse;
		min-width: 100%;
	}
	th,
	td {
		padding: 0.5rem 1rem 0.5rem 0;
		text-align: right;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		border-bottom: 1px solid var(--line);
	}
	th:first-child,
	td:nth-child(2),
	td:nth-child(3),
	thead th:nth-child(2),
	thead th:nth-child(3) {
		text-align: left;
	}
	thead th {
		color: var(--muted);
		font-weight: 500;
	}
</style>
