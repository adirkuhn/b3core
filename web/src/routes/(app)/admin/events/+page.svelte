<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import EventTable from '#lib/components/EventTable.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>{t('admin.events')} | b3core</title></svelte:head>

<h1>{t('admin.events')}</h1>
<form class="row">
	<div class="field">
		<label for="type">{t('admin.event_type')}</label>
		<select id="type" name="type" value={data.filter.type ?? ''}>
			<option value="">{t('admin.all_types')}</option>
			{#each data.types as type (type)}<option>{type}</option>{/each}
		</select>
	</div>
	<div class="field tenant">
		<label for="tenant">{t('admin.organisation_id')}</label>
		<input
			id="tenant"
			name="tenant_id"
			pattern={'[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}'}
			title={t('admin.id_example')}
			value={data.filter.tenant_id ?? ''}
		/>
	</div>
	<button type="submit">{t('admin.filter')}</button>
</form>
{#if data.page.items.length}
	<EventTable events={data.page.items} />
{:else}
	<p>{t('admin.no_events')} <a href="/admin/events">{t('admin.show_all_events')}</a></p>
{/if}
<Pager next={data.page.next_cursor} />

<style>
	.tenant {
		flex: 0 1 24rem;
	}
</style>
