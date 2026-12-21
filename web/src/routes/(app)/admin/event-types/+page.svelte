<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>{t('admin.routing')} | b3core</title></svelte:head>

<h1>{t('admin.event_routing')}</h1>
<p>{t('admin.routing_intro')}</p>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={t('admin.event_types')} tabindex="0">
	<table>
		<thead>
			<tr>
				<th>{t('admin.event')}</th><th>{t('admin.meaning')}</th><th>{t('admin.subject')}</th><th>
					{t('admin.consumers')}
				</th>
			</tr>
		</thead>
		<tbody>
			{#each data.types as type (type.type)}
				<tr>
					<td><a href="/admin/events?type={encodeURIComponent(type.type)}">{type.type}</a></td>
					<td class="meaning">{type.description}</td>
					<td class="uri">{type.subject}</td>
					<td>{type.consumers.join(', ') || t('admin.none')}</td>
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
