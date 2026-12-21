<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Notice from '#lib/components/Notice.svelte';
	import State from '#lib/components/State.svelte';
	import Time from '#lib/components/Time.svelte';

	let { letter }: { letter: Schemas['DeadLetter'] } = $props();
	const action = new Action();
	const params = $derived({ path: { id: letter.id } });

	const retry = () =>
		action.run(async () => {
			await call(api.POST('/api/v1/admin/dead-letters/{id}/retry', { params }));
			await invalidateAll();
		});
	const archive = () =>
		action.run(async () => {
			await call(api.POST('/api/v1/admin/dead-letters/{id}/archive', { params }));
			await invalidateAll();
		});
</script>

<article>
	<div class="row">
		<h2><a href="/admin/events/{letter.event_id}">{letter.event_type}</a></h2>
		<State state={letter.status} />
	</div>
	<p class="reason">{letter.reason}</p>
	<p class="hint">
		{t('admin.gave_up', {
			who: letter.consumer ? t('admin.consumer', { name: letter.consumer }) : t('admin.relay'),
			n: letter.attempts
		})}
		<Time at={letter.created_at} />
	</p>
	<Notice error={action.error} />
	{#if letter.status === 'open'}
		<div class="row">
			<button type="button" disabled={action.busy} onclick={retry}>{t('admin.retry')}</button>
			<button type="button" disabled={action.busy} onclick={archive}>{t('admin.archive')}</button>
		</div>
	{/if}
</article>

<style>
	article {
		display: grid;
		gap: 0.6rem;
		padding-block: 1rem;
		border-top: 1px solid var(--line);
	}
	.row {
		align-items: center;
	}
	.reason {
		overflow-wrap: anywhere;
	}
</style>
