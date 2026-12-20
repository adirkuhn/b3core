<script lang="ts">
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Routing | b3core</title></svelte:head>

<h1>Event routing</h1>
<p>Every type of event, the subject that carries it and the consumers that handle it.</p>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label="Event types" tabindex="0">
	<table>
		<thead><tr><th>Event</th><th>Meaning</th><th>Subject</th><th>Consumers</th></tr></thead>
		<tbody>
			{#each data.types as type (type.type)}
				<tr>
					<td><a href="/admin/events?type={encodeURIComponent(type.type)}">{type.type}</a></td>
					<td class="meaning">{type.description}</td>
					<td class="uri">{type.subject}</td>
					<td>{type.consumers.join(', ') || 'None'}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>

<style>
	.meaning {
		min-width: 16rem;
	}
</style>
