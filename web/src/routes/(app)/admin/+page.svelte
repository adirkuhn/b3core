<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import EventTable from '#lib/components/EventTable.svelte';
	import Flow from '#lib/components/Flow.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>{t('admin.overview')} | b3core</title></svelte:head>

<h1>{t('admin.event_delivery')}</h1>
<Flow outbox={data.outbox} openLetters={data.openLetters} />
<h2>{t('admin.latest_events')}</h2>
<EventTable events={data.events} />
<p><a href="/admin/events">{t('admin.show_all_events')}</a></p>
