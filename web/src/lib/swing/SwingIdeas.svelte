<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatDay } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import SwingTable from './SwingTable.svelte';
	import { swingSetups, type SwingQuery } from './swing.ts';

	let { page, query }: { page: Schemas['SwingIdeaList']; query: SwingQuery } = $props();
	const filtered = $derived(query.direction !== undefined || query.setup !== undefined);
	const submit = (e: Event & { currentTarget: HTMLSelectElement }) => e.currentTarget.form?.requestSubmit();
</script>

<p>
	{t('swing.intro')}
	{#if page.session}{t('swing.session', { day: formatDay(page.session) })}{/if}
	<strong>{t('swing.advice')}</strong>
</p>
<form method="GET" action="/suggestions">
	<input type="hidden" name="view" value="swing" />
	<label>
		{t('swing.side')}
		<select name="direction" value={query.direction ?? ''} onchange={submit}>
			<option value="">{t('swing.any')}</option>
			<option value="bullish">{t('swing.buy')}</option>
			<option value="bearish">{t('swing.sell')}</option>
		</select>
	</label>
	<label>
		{t('swing.reason')}
		<select name="setup" value={query.setup ?? ''} onchange={submit}>
			<option value="">{t('swing.any')}</option>
			{#each swingSetups as s (s)}
				<option value={s}>
					{s === 'trend' || s === 'range_edge' || s === 'reversal' ? t(`swing.setup.${s}`) : t(`setup.${s}`)}
				</option>
			{/each}
		</select>
	</label>
	<noscript><button type="submit">{t('ideas.filter')}</button></noscript>
</form>

{#if !page.session}
	<p>{t('swing.not_scanned')}</p>
{:else if filtered && !page.watched.length && !page.most_traded.length}
	<p>{t('swing.no_match')}</p>
{:else}
	{#if page.watched.length || !filtered}
		<h2>{t('swing.watched')}</h2>
		{#if page.watched.length}
			<SwingTable items={page.watched} label={t('swing.watched')} />
		{:else}
			<p>{t('swing.no_watchlist')} <a href="/watch">{t('swing.open_watchlist')}</a></p>
		{/if}
	{/if}
	{#if page.most_traded.length || !filtered}
		<h2>{t('swing.most_traded')}</h2>
		{#if page.most_traded.length}
			<SwingTable items={page.most_traded} label={t('swing.most_traded')} />
		{:else}
			<p>{t('swing.no_ideas')}</p>
		{/if}
	{/if}
{/if}

<style>
	h2 {
		margin: 1.5rem 0 0.5rem;
	}
	form {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem 1.5rem;
		margin-block: 1rem;
	}
	select {
		width: auto;
		max-width: 100%;
	}
</style>
