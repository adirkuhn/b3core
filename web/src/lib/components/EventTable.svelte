<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import State from './State.svelte';
	import Time from './Time.svelte';

	let { events }: { events: Schemas['Event'][] } = $props();
</script>

<!-- A wide table scrolls inside its own region, which needs the keyboard focus. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label="Events" tabindex="0">
	<table>
		<thead><tr><th>Event</th><th>Occurred</th><th>Entity</th><th>Delivery</th></tr></thead>
		<tbody>
			{#each events as event (event.id)}
				<tr>
					<td><a href="/admin/events/{event.id}">{event.type}</a></td>
					<td><Time at={event.occurred_at} /></td>
					<td class="uri">{event.entity_uri}</td>
					<td><State state={event.delivery} /></td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>
