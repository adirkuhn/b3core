<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { familiesOf, matches } from './catalog.ts';
	import StrategyRow from './StrategyRow.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	let search = $state('');
	const groups = $derived(familiesOf(data.strategies.filter((s) => matches(s, search))));
	const off = $derived(data.strategies.filter((s) => !s.enabled).length);
</script>

<svelte:head><title>{t('admin.strategies')} | b3core</title></svelte:head>

<h1>{t('admin.strategies')}</h1>
<p class="intro">{t('strategies.intro')}</p>
<p class="count">{t('strategies.count', { n: data.strategies.length, off })}</p>
<p><a class="button" href="/admin/strategies/new">{t('strategies.new')}</a></p>

<label class="search">
	<span>{t('strategies.search')}</span>
	<input type="search" bind:value={search} />
</label>

{#each groups as g (g.family)}
	<section aria-labelledby="family-{g.family}">
		<h2 id="family-{g.family}">{t(`strategies.family.${g.family}`)}</h2>
		<p class="intro">{t(`strategies.family.${g.family}.intro`)}</p>
		<ul>
			{#each g.strategies as strategy (strategy.structure)}
				<StrategyRow {strategy} />
			{/each}
		</ul>
	</section>
{:else}
	<p>{t('strategies.none')}</p>
{/each}

<style>
	.intro {
		max-width: 66ch;
		line-height: 1.5;
	}
	.count {
		color: var(--muted);
	}
	.search {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		max-width: 22rem;
		margin-top: 1rem;
	}
	section {
		max-width: 52rem;
		margin-top: 2rem;
	}
	h2 {
		font-size: 1.35rem;
	}
	section > .intro {
		margin: 0.4rem 0 0.5rem;
		color: var(--muted);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
</style>
