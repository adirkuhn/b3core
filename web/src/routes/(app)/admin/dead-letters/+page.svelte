<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Pager from '#lib/components/Pager.svelte';
	import DeadLetter from './DeadLetter.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const views = [
		{ status: undefined, label: 'admin.view_all' },
		{ status: 'open', label: 'admin.view_open' },
		{ status: 'retried', label: 'admin.view_retried' },
		{ status: 'archived', label: 'admin.view_archived' }
	] as const;
</script>

<svelte:head><title>{t('admin.failures')} | b3core</title></svelte:head>

<h1>{t('admin.failed_deliveries')}</h1>
<p>{t('admin.failures_intro')}</p>
<nav class="row" aria-label={t('admin.filter')}>
	{#each views as { status, label } (label)}
		<a
			href={status ? `/admin/dead-letters?status=${status}` : '/admin/dead-letters'}
			aria-current={data.status === status ? 'page' : undefined}
		>
			{t(label)}
		</a>
	{/each}
</nav>
{#each data.page.items as letter (letter.id)}
	<DeadLetter {letter} />
{:else}
	<p>{data.status === 'open' ? t('admin.nothing_open') : t('admin.no_failures')}</p>
{/each}
<Pager next={data.page.next_cursor} />

<style>
	nav a[aria-current] {
		color: var(--ink);
		font-weight: 600;
		text-decoration: none;
	}
</style>
