<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import { formatDay } from '#lib/market/format.ts';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const tabs = [
		{ href: '/suggestions', label: 'All', value: undefined },
		{ href: '/suggestions?status=open', label: 'Open', value: 'open' },
		{ href: '/suggestions?status=executed', label: 'Executed', value: 'executed' },
		{ href: '/suggestions?status=ignored', label: 'Ignored', value: 'ignored' }
	];
</script>

<svelte:head><title>Suggestions | b3core</title></svelte:head>

<h1>Suggestions</h1>
<Tabs label="State" {tabs} current={data.status} />
{#if data.page.items.length}
	<div class="cards">
		{#each data.page.items as suggestion (suggestion.id)}
			<section>
				<p>
					<a href="/assets/{suggestion.underlying}">{suggestion.underlying}</a> after {formatDay(
						suggestion.date
					)}
				</p>
				<SuggestionCard {suggestion} />
			</section>
		{/each}
	</div>
{:else}
	<p>No suggestions here. Open an asset in the <a href="/assets">market</a> and ask for positions.</p>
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
