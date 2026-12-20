<script lang="ts">
	import EventTable from '#lib/components/EventTable.svelte';
	import Flow from '#lib/components/Flow.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Overview | b3core</title></svelte:head>

<h1>Event delivery</h1>
<Flow outbox={data.outbox} openLetters={data.openLetters} />
<h2>Latest events</h2>
<EventTable events={data.events} />
<p><a href="/admin/events">Show all events</a></p>
