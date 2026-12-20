<script lang="ts">
	import State from '#lib/components/State.svelte';
	import Time from '#lib/components/Time.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const event = $derived(data.detail.event);
</script>

<svelte:head><title>{event.type} | b3core</title></svelte:head>

<h1>{event.type}</h1>
<dl>
	<dt>Occurred</dt>
	<dd><Time at={event.occurred_at} /></dd>
	<dt>Delivery</dt>
	<dd><State state={event.delivery} /> after {data.detail.attempts} failed attempts</dd>
	{#if data.detail.last_error}
		<dt>Last error</dt>
		<dd>{data.detail.last_error}</dd>
	{/if}
	<dt>Handled by</dt>
	<dd>{data.detail.processed_by.join(', ') || 'No consumer so far'}</dd>
	<dt>Entity</dt>
	<dd>{event.entity_uri}</dd>
	<dt>Caused by</dt>
	<dd>{event.actor_uri}</dd>
	<dt>Organisation</dt>
	<dd><a href="/admin/events?tenant_id={event.tenant_id}">{event.tenant_id}</a></dd>
	<dt>Correlation ID</dt>
	<dd>{event.correlation_id}</dd>
	<dt>URI</dt>
	<dd>{event.uri}</dd>
</dl>
<h2>Payload</h2>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label="Payload" tabindex="0">
	<pre>{JSON.stringify(data.detail.payload, null, 2)}</pre>
</div>

<style>
	pre {
		margin: 0;
		padding: 1rem;
	}
</style>
