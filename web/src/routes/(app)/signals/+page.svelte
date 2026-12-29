<script lang="ts">
	import { goto } from '$app/navigation';
	import { setups } from '#lib/alerts/alerts.ts';
	import { page } from '$app/state';
	import Previews from '#lib/alerts/Previews.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import type { Schemas } from '#lib/api/client.ts';
	import { poll } from '#lib/realtime/poll.ts';
	import { readPreviews } from '#lib/realtime/read.ts';
	import {
		formatChange,
		formatCompactMoney,
		formatDecimal,
		formatShortDay,
		formatPrice
	} from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	let read = $state<Schemas['Notification'][]>();
	const previews = $derived(read ?? data.previews ?? []);
	$effect(() =>
		poll(
			() => readPreviews(),
			(got) => (read = got)
		)
	);

	function filter(name: 'setup' | 'direction' | 'status', value: string) {
		const query = new URLSearchParams(page.url.search);
		query.delete('cursor');
		if (value) query.set(name, value);
		else query.delete(name);
		return goto(`?${query}`, { reset: false });
	}
</script>

<svelte:head><title>{t('signals.title')} | b3core</title></svelte:head>

<h1>{t('signals.title')}</h1>
<p class="intro">{t('signals.intro')} <strong>{t('signals.advice')}</strong></p>

<Previews {previews} />

<div class="filters">
	<label>
		{t('signals.setup')}
		<select value={data.query.setup ?? ''} onchange={(e) => filter('setup', e.currentTarget.value)}>
			<option value="">{t('signals.all')}</option>
			{#each setups as s (s)}<option value={s}>{t(`setup.${s}`)}</option>{/each}
		</select>
	</label>
	<label>
		{t('signals.direction')}
		<select value={data.query.direction ?? ''} onchange={(e) => filter('direction', e.currentTarget.value)}>
			<option value="">{t('signals.all')}</option>
			<option value="bullish">{t('signals.bullish')}</option>
			<option value="bearish">{t('signals.bearish')}</option>
		</select>
	</label>
	<label>
		{t('signals.status')}
		<select value={data.query.status ?? ''} onchange={(e) => filter('status', e.currentTarget.value)}>
			<option value="">{t('signals.all')}</option>
			<option value="pending">{t('signals.pending')}</option>
			<option value="confirmed">{t('signals.confirmed')}</option>
		</select>
	</label>
	<a href="/alerts">{t('signals.alerts_link')}</a>
</div>

{#if data.page.items.length}
	<p class="small">{t('signals.count', { count: data.page.total })}</p>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={t('signals.title')} tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('signals.share')}</th>
					<th>{t('signals.setup')}</th>
					<th>{t('signals.direction')}</th>
					<th>{t('signals.session')}</th>
					<th class="number">{t('signals.level')}</th>
					<th class="number">{t('signals.close')}</th>
					<th class="number">{t('signals.distance')}</th>
					<th>{t('signals.status')}</th>
					<th class="number">{t('signals.rsi')}</th>
					<th class="number">{t('signals.liquidity')}</th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as s (s.uri)}
					{@render row(s)}
				{/each}
			</tbody>
		</table>
	</div>
	<Pager next={data.page.next_cursor} />
{:else}
	<p>{t('signals.empty')}</p>
{/if}

{#snippet row(s: (typeof data.page.items)[number])}
	<tr>
		<th scope="row">
			<a href="/assets/{encodeURIComponent(s.ticker)}">{s.ticker}</a>
			{#if s.watched}<span class="small watched">{t('signals.watched')}</span>{/if}
			<span class="small name">{s.name}</span>
		</th>
		<td>{t(`setup.${s.setup.name}`)}</td>
		<td class={['nowrap', s.setup.direction === 'bullish' ? 'gain' : 'loss']}>
			{s.setup.direction === 'bullish' ? '▲' : '▼'}
			{t(`signals.${s.setup.direction}_short`)}
		</td>
		<td class="nowrap">{formatShortDay(s.setup.date)}</td>
		<td class="number">{s.setup.level === undefined ? '–' : formatPrice(s.setup.level)}</td>
		<td class="number">{formatPrice(s.close)}</td>
		<td class="number">{s.distance === undefined ? '–' : formatChange(s.distance)}</td>
		<td>
			{#if s.confirmed_on}
				<strong>{t('signals.confirmed_on', { day: formatShortDay(s.confirmed_on) })}</strong>
			{:else if s.setup.status}
				{t('signals.pending')}
			{:else}–{/if}
		</td>
		<td class="number">
			{#if s.setup.rsi_line}
				{formatDecimal(s.setup.rsi_line.from.value)} → {formatDecimal(s.setup.rsi_line.to.value)}
			{:else}–{/if}
		</td>
		<td class="number">{formatCompactMoney(s.liquidity)}</td>
	</tr>
{/snippet}

<style>
	.watched {
		margin-left: 0.4rem;
		color: var(--accent);
		font-weight: 600;
	}
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.75rem 1.5rem;
	}
	.filters select {
		width: auto;
	}
	.nowrap {
		white-space: nowrap;
	}
	.name {
		display: block;
		font-weight: 400;
	}
	td,
	th {
		padding: 0.3rem 0.6rem;
	}
</style>
