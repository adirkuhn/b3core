<script lang="ts">
	import { invalidate } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { parsePrice } from '#lib/watch/watch.ts';
	import Item from './Item.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const action = new Action();
	let ticker = $state('');
	let buy = $state('');
	let sell = $state('');
	const symbol = $derived(ticker.trim().toUpperCase());
	const levels = $derived({ buy: parsePrice(buy), sell: parsePrice(sell) });
	const invalid = $derived(
		Number.isNaN(levels.buy) ||
			Number.isNaN(levels.sell) ||
			(levels.buy !== undefined && levels.sell !== undefined && levels.buy >= levels.sell)
	);
	const full = $derived(data.watchlist.items.length >= 50);

	const add = (e: SubmitEvent) => {
		e.preventDefault();
		return action.run(
			async () => {
				await call(
					api.PUT('/api/v1/watchlist/{ticker}', {
						params: { path: { ticker: symbol } },
						body: { buy_below: levels.buy, sell_above: levels.sell }
					})
				);
				ticker = buy = sell = '';
				await invalidate('app:watch');
			},
			t('watch.added', { ticker: symbol })
		);
	};
</script>

<svelte:head><title>{t('watch.title')} | b3core</title></svelte:head>

<h1>{t('watch.title')}</h1>
<p class="intro">{t('watch.intro')} <strong>{t('signals.advice')}</strong></p>
<p class="small"><a href="/alerts">{t('watch.alerts_link')}</a></p>

<form class="add" onsubmit={add}>
	<label>
		{t('watch.ticker')}
		<input
			bind:value={ticker}
			required
			pattern="[A-Za-z][A-Za-z0-9]{'{3}'}[0-9]{'{1,2}'}"
			autocomplete="off"
			spellcheck="false"
		/>
	</label>
	<label>
		{t('watch.buy_below')}
		<input bind:value={buy} inputmode="decimal" autocomplete="off" />
	</label>
	<label>
		{t('watch.sell_above')}
		<input bind:value={sell} inputmode="decimal" autocomplete="off" />
	</label>
	<button type="submit" disabled={invalid || full || !symbol || action.busy}>{t('watch.add')}</button>
</form>
{#if invalid}<p class="warn small" role="alert">{t('watch.levels_invalid')}</p>{/if}
{#if full}<p class="small">{t('watch.full')}</p>{/if}
<Notice error={action.error} done={action.done} />

{#if data.watchlist.items.length}
	<div class="items">
		{#each data.watchlist.items as item (item.ticker)}
			<Item {item} live={data.live?.[item.ticker]} />
		{/each}
	</div>
{:else}
	<p>{t('watch.empty')}</p>
{/if}

<style>
	.add {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.75rem 1rem;
	}
	.add input {
		width: 9rem;
	}
	.items {
		display: grid;
		gap: 1rem;
	}
	@media (max-width: 40rem) {
		.add label {
			display: grid;
			gap: 0.25rem;
		}
	}
</style>
