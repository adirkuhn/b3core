<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import MarketIdeas from '#lib/market/MarketIdeas.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import OddsSort from '#lib/market/OddsSort.svelte';
	import SwingIdeas from '#lib/swing/SwingIdeas.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const tabs = $derived([
		{ href: '/suggestions', label: t('ideas.all'), value: undefined },
		{ href: '/suggestions?status=open', label: t('ideas.open'), value: 'open' },
		{ href: '/suggestions?status=executed', label: t('ideas.executed'), value: 'executed' },
		{ href: '/suggestions?status=ignored', label: t('ideas.ignored'), value: 'ignored' },
		{ href: '/suggestions?view=market', label: t('ideas.market_today'), value: 'market' }
	]);
	const kinds = $derived([
		{ href: '/suggestions', label: t('ideas.options'), value: 'options' },
		{ href: '/suggestions?view=swing', label: t('ideas.swing'), value: 'swing' }
	]);
	const current = $derived(
		data.view === 'market' ? 'market' : data.view === 'mine' ? data.status : undefined
	);
</script>

<svelte:head><title>{t('ideas.title')} | b3core</title></svelte:head>

<h1>{t('ideas.title')}</h1>
<Tabs label={t('ideas.kind')} tabs={kinds} current={data.view === 'swing' ? 'swing' : 'options'} />
{#if data.view !== 'swing'}<Tabs label={t('ideas.state')} {tabs} {current} />{/if}
{#if data.view === 'swing'}
	<SwingIdeas page={data.swing} query={data.query} />
{:else if data.view === 'market'}
	<MarketIdeas page={data.ideas} structure={data.structure} sort={data.sort} />
	<Pager next={data.ideas.next_cursor} first={t('ideas.first_page')} following={t('ideas.next_page')} />
{:else}
	<form method="GET" action="/suggestions">
		{#if data.status}<input type="hidden" name="status" value={data.status} />{/if}
		<OddsSort
			id="mine-sort"
			name="sort"
			value={data.sort}
			options={['theoretical', 'historical', 'chart', 'newest']}
		/>
		<noscript><button type="submit">{t('ideas.filter')}</button></noscript>
	</form>
	{#if data.page.items.length}
		<div class="cards">
			{#each data.page.items as suggestion (suggestion.id)}
				<SuggestionCard {suggestion} named />
			{/each}
		</div>
	{:else}
		<p>
			{t('ideas.empty')} <a href="/assets">{t('ideas.market')}</a>
			{t('ideas.empty_end')}
			<a href="/suggestions?view=market">{t('ideas.see_market')}</a>
		</p>
	{/if}
	{#if data.sort === 'newest'}
		<Pager next={data.page.next_cursor} />
	{:else}
		<Pager next={data.page.next_cursor} first={t('ideas.first_page')} following={t('ideas.next_page')} />
	{/if}
{/if}

<style>
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 26rem), 1fr));
		gap: 1.5rem;
	}
</style>
