<script lang="ts">
	import EventTable from '#lib/components/EventTable.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Events | b3core</title></svelte:head>

<h1>Events</h1>
<form class="row">
	<div class="field">
		<label for="type">Event type</label>
		<select id="type" name="type" value={data.filter.type ?? ''}>
			<option value="">All types</option>
			{#each data.types as type (type)}<option>{type}</option>{/each}
		</select>
	</div>
	<div class="field tenant">
		<label for="tenant">Organisation ID</label>
		<input
			id="tenant"
			name="tenant_id"
			pattern={'[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}'}
			title="An ID such as 0197a3c2-7b1e-7c44-9d35-2f6a8e1b4c90"
			value={data.filter.tenant_id ?? ''}
		/>
	</div>
	<button type="submit">Filter</button>
</form>
{#if data.page.items.length}
	<EventTable events={data.page.items} />
{:else}
	<p>No events match this filter. <a href="/admin/events">Show all events</a></p>
{/if}
<Pager next={data.page.next_cursor} />

<style>
	.tenant {
		flex: 0 1 24rem;
	}
</style>
