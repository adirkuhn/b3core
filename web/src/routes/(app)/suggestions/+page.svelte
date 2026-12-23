<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import MarketIdeas from '#lib/market/MarketIdeas.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const tabs = $derived([
		{ href: '/suggestions', label: t('ideas.all'), value: undefined },
		{ href: '/suggestions?status=open', label: t('ideas.open'), value: 'open' },
		{ href: '/suggestions?status=executed', label: t('ideas.executed'), value: 'executed' },
		{ href: '/suggestions?status=ignored', label: t('ideas.ignored'), value: 'ignored' },
		{ href: '/suggestions?view=market', label: t('ideas.market_today'), value: 'market' }
	]);
	const current = $derived(data.view === 'market' ? 'market' : data.status);
</script>

<svelte:head><title>{t('ideas.title')} | b3core</title></svelte:head>

<h1>{t('ideas.title')}</h1>
<Tabs label={t('ideas.state')} {tabs} {current} />
{#if data.view === 'market'}
	<MarketIdeas page={data.ideas} structure={data.structure} />
	<Pager next={data.ideas.next_cursor} />
{:else}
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
	<Pager next={data.page.next_cursor} />
{/if}

<style>
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 26rem), 1fr));
		gap: 1.5rem;
	}
</style>
