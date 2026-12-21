<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import State from '#lib/components/State.svelte';
	import Time from '#lib/components/Time.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const event = $derived(data.detail.event);
</script>

<svelte:head><title>{event.type} | b3core</title></svelte:head>

<h1>{event.type}</h1>
<dl>
	<dt>{t('admin.occurred')}</dt>
	<dd><Time at={event.occurred_at} /></dd>
	<dt>{t('admin.delivery')}</dt>
	<dd><State state={event.delivery} /> {t('admin.after_attempts', { n: data.detail.attempts })}</dd>
	{#if data.detail.last_error}
		<dt>{t('admin.last_error')}</dt>
		<dd>{data.detail.last_error}</dd>
	{/if}
	<dt>{t('admin.handled_by')}</dt>
	<dd>{data.detail.processed_by.join(', ') || t('admin.no_consumer')}</dd>
	<dt>{t('admin.entity')}</dt>
	<dd>{event.entity_uri}</dd>
	<dt>{t('admin.caused_by')}</dt>
	<dd>{event.actor_uri}</dd>
	<dt>{t('admin.organisation')}</dt>
	<dd><a href="/admin/events?tenant_id={event.tenant_id}">{event.tenant_id}</a></dd>
	<dt>{t('admin.correlation_id')}</dt>
	<dd>{event.correlation_id}</dd>
	<dt>{t('admin.uri')}</dt>
	<dd>{event.uri}</dd>
</dl>
<h2>{t('admin.payload')}</h2>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={t('admin.payload')} tabindex="0">
	<pre>{JSON.stringify(data.detail.payload, null, 2)}</pre>
</div>

<style>
	pre {
		margin: 0;
		padding: 1rem;
	}
</style>
