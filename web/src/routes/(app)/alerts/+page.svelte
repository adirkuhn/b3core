<script lang="ts">
	import { invalidate, invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { isTelegramLink, parseTickers } from '#lib/alerts/alerts.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { describeNotification, notificationLink, notificationSource } from '#lib/alerts/describe.ts';
	import { formatMoment } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const action = new Action();
	const telegramAction = new Action();

	// The form starts from the stored rule and is edited locally.
	let bullish = $state(true);
	let bearish = $state(true);
	let onConfirm = $state(true);
	let telegram = $state(false);
	let watchLevels = $state(true);
	let watchSetups = $state(true);
	let watchIdeas = $state(true);
	let journal = $state(true);
	let tickers = $state('');
	$effect.pre(() => {
		const r = data.rule;
		bullish = r?.bullish ?? true;
		bearish = r?.bearish ?? true;
		onConfirm = r?.on_confirm ?? true;
		telegram = r?.telegram ?? false;
		watchLevels = r?.watch_levels ?? true;
		watchSetups = r?.watch_setups ?? true;
		watchIdeas = r?.watch_ideas ?? true;
		journal = r?.journal ?? true;
		tickers = r?.tickers.join(', ') ?? '';
	});
	const parsed = $derived(parseTickers(tickers));
	const asks = $derived(bullish || bearish || watchLevels || watchSetups || watchIdeas || journal);
	const valid = $derived(asks && parsed.invalid.length === 0 && parsed.tickers.length <= 50);
	let link = $state<Schemas['TelegramLink'] | undefined>();

	const save = (e: SubmitEvent) => {
		e.preventDefault();
		return action.run(async () => {
			await call(
				api.PUT('/api/v1/alerts/rules', {
					body: {
						bullish,
						bearish,
						tickers: parsed.tickers,
						on_confirm: onConfirm,
						telegram,
						watch_levels: watchLevels,
						watch_setups: watchSetups,
						watch_ideas: watchIdeas,
						journal
					}
				})
			);
			await invalidateAll();
		}, t('alerts.saved'));
	};
	const remove = () =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/alerts/rules'));
			await invalidateAll();
		}, t('alerts.removed'));
	const startLink = () =>
		telegramAction.run(async () => {
			link = await call(api.POST('/api/v1/notifications/telegram/link'));
		});
	const unlink = () =>
		telegramAction.run(async () => {
			await call(api.DELETE('/api/v1/notifications/telegram'));
			link = undefined;
			await invalidateAll();
		}, t('alerts.telegram_unlinked_done'));
	const readAll = () =>
		action.run(async () => {
			await call(api.POST('/api/v1/notifications/read'));
			await invalidate('app:notifications');
		}, t('alerts.read_done'));
</script>

<svelte:head><title>{t('alerts.title')} | b3core</title></svelte:head>

<h1>{t('alerts.title')}</h1>
<p class="intro">{t('alerts.intro')} <strong>{t('signals.advice')}</strong></p>

<section aria-labelledby="rule">
	<h2 id="rule">{t('alerts.rule')}</h2>
	{#if !data.rule}<p class="small">{t('alerts.no_rule')}</p>{/if}
	<form class="stack" onsubmit={save}>
		<fieldset>
			<legend>{t('alerts.watch')}</legend>
			<label><input type="checkbox" bind:checked={watchLevels} /> {t('alerts.watch_levels')}</label>
			<label><input type="checkbox" bind:checked={watchSetups} /> {t('alerts.watch_setups')}</label>
			<label><input type="checkbox" bind:checked={watchIdeas} /> {t('alerts.watch_ideas')}</label>
		</fieldset>
		<fieldset>
			<legend>{t('alerts.journal')}</legend>
			<label><input type="checkbox" bind:checked={journal} /> {t('alerts.journal_trades')}</label>
		</fieldset>
		<fieldset>
			<legend>{t('alerts.breakouts')}</legend>
			<label><input type="checkbox" bind:checked={bullish} /> {t('alerts.bullish')}</label>
			<label><input type="checkbox" bind:checked={bearish} /> {t('alerts.bearish')}</label>
			<label><input type="checkbox" bind:checked={onConfirm} /> {t('alerts.on_confirm')}</label>
			<label>
				{t('alerts.tickers')}
				<input bind:value={tickers} autocomplete="off" spellcheck="false" aria-describedby="tickers-help" />
			</label>
		</fieldset>
		<p id="tickers-help" class="small">{t('alerts.tickers_help')}</p>
		<label>
			<input type="checkbox" bind:checked={telegram} disabled={!data.telegram.available} />
			{t('alerts.telegram')}
		</label>
		{#if !asks}<p class="warn small" role="alert">{t('alerts.nothing')}</p>{/if}
		{#if parsed.invalid.length}
			<p class="warn small" role="alert">
				{t('alerts.tickers_invalid', { list: parsed.invalid.join(', ') })}
			</p>
		{/if}
		<div class="actions">
			<button type="submit" disabled={!valid || action.busy}>{t('alerts.save')}</button>
			{#if data.rule}
				<button type="button" onclick={remove} disabled={action.busy}>{t('alerts.remove')}</button>
			{/if}
		</div>
	</form>
	<Notice error={action.error} done={action.done} />
</section>

<section aria-labelledby="telegram">
	<h2 id="telegram">{t('alerts.telegram_title')}</h2>
	{#if !data.telegram.available}
		<p>{t('alerts.telegram_unavailable')}</p>
	{:else if data.telegram.linked}
		<p>{t('alerts.telegram_linked')}</p>
		<button type="button" onclick={unlink} disabled={telegramAction.busy}>
			{t('alerts.telegram_unlink')}
		</button>
	{:else}
		<p>{t('alerts.telegram_unlinked')}</p>
		{#if link && isTelegramLink(link.url)}
			<p>
				<a class="button" href={link.url} target="_blank" rel="noopener noreferrer">
					{t('alerts.telegram_open')}
				</a>
			</p>
			<p class="small">{t('alerts.telegram_expires', { time: formatMoment(link.expires_at) })}</p>
		{:else}
			<button type="button" onclick={startLink} disabled={telegramAction.busy}>
				{t('alerts.telegram_link')}
			</button>
		{/if}
	{/if}
	<Notice error={telegramAction.error} done={telegramAction.done} />
</section>

<section aria-labelledby="inbox">
	<h2 id="inbox">{t('alerts.inbox')}</h2>
	{#if data.inbox.items.length}
		<p class="small">
			{t('alerts.unread', { count: data.inbox.unread })}
			{#if data.inbox.unread}
				<button type="button" onclick={readAll} disabled={action.busy}>{t('alerts.read_all')}</button>
			{/if}
		</p>
		<ul class="inbox">
			{#each data.inbox.items as n (n.id)}
				<li class={{ unread: !n.read_at }}>
					{#if n.direction}
						<span class={n.direction === 'bullish' ? 'gain' : 'loss'} aria-hidden="true">
							{n.direction === 'bullish' ? '▲' : '▼'}
						</span>
					{:else}
						<span aria-hidden="true">●</span>
					{/if}
					<a href={notificationLink(n)}>{describeNotification(n)}</a>
					{#if notificationSource(n)}<small class="source">{notificationSource(n)}</small>{/if}
					{#if !n.read_at}<span class="badge">{t('alerts.new')}</span>{/if}
					<span class="small">{formatMoment(n.created_at)}</span>
				</li>
			{/each}
		</ul>
	{:else}
		<p>{t('alerts.inbox_empty')}</p>
	{/if}
</section>

<style>
	section {
		max-width: 48rem;
	}
	fieldset {
		display: grid;
		gap: 0.4rem;
		border: 0;
		padding: 0;
		margin: 0;
	}
	legend {
		font-weight: 600;
		margin-bottom: 0.25rem;
	}
	label:has(> input[type='checkbox']) {
		display: flex;
		gap: 0.5rem;
		align-items: center;
	}
	input[type='checkbox'] {
		width: auto;
	}
	.actions {
		display: flex;
		gap: 0.75rem;
	}
	.inbox {
		list-style: none;
		padding: 0;
		margin: 0;
		display: grid;
		gap: 0.25rem;
	}
	.inbox li {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 0.6rem;
		align-items: baseline;
		padding: 0.4rem 0.6rem;
		border-left: 3px solid transparent;
	}
	.inbox li.unread {
		border-color: var(--accent);
		background: var(--surface);
	}
	.badge {
		font-size: 0.75rem;
		font-weight: 600;
		color: var(--accent);
	}
</style>
