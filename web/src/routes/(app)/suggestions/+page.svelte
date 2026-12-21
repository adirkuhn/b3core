<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import { formatDay } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const tabs = $derived([
		{ href: '/suggestions', label: t('ideas.all'), value: undefined },
		{ href: '/suggestions?status=open', label: t('ideas.open'), value: 'open' },
		{ href: '/suggestions?status=executed', label: t('ideas.executed'), value: 'executed' },
		{ href: '/suggestions?status=ignored', label: t('ideas.ignored'), value: 'ignored' }
	]);
</script>

<svelte:head><title>{t('ideas.title')} | b3core</title></svelte:head>

<h1>{t('ideas.title')}</h1>
<Tabs label={t('ideas.state')} {tabs} current={data.status} />
{#if data.page.items.length}
	<div class="cards">
		{#each data.page.items as suggestion (suggestion.id)}
			<section>
				<p>
					<a href="/assets/{suggestion.underlying}">{suggestion.underlying}</a>
					{t('ideas.after', { day: formatDay(suggestion.date) })}
				</p>
				<SuggestionCard {suggestion} />
			</section>
		{/each}
	</div>
{:else}
	<p>{t('ideas.empty')} <a href="/assets">{t('ideas.market')}</a> {t('ideas.empty_end')}</p>
{/if}
<Pager next={data.page.next_cursor} />

<style>
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 26rem), 1fr));
		gap: 1.5rem;
	}
	section {
		display: grid;
		gap: 0.4rem;
		align-content: start;
	}
</style>
