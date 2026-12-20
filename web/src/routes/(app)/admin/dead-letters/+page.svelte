<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import DeadLetter from './DeadLetter.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const views = [
		{ status: undefined, label: 'All' },
		{ status: 'open', label: 'Needs attention' },
		{ status: 'retried', label: 'Retried' },
		{ status: 'archived', label: 'Archived' }
	];
</script>

<svelte:head><title>Failures | b3core</title></svelte:head>

<h1>Failed deliveries</h1>
<p>Retry an event after fixing the cause, or archive it when it no longer matters.</p>
<nav class="row" aria-label="Filter">
	{#each views as { status, label } (label)}
		<a
			href={status ? `/admin/dead-letters?status=${status}` : '/admin/dead-letters'}
			aria-current={data.status === status ? 'page' : undefined}
		>
			{label}
		</a>
	{/each}
</nav>
{#each data.page.items as letter (letter.id)}
	<DeadLetter {letter} />
{:else}
	<p>{data.status === 'open' ? 'Nothing needs your attention.' : 'There are no failures in this list.'}</p>
{/each}
<Pager next={data.page.next_cursor} />

<style>
	nav a[aria-current] {
		color: var(--ink);
		font-weight: 600;
		text-decoration: none;
	}
</style>
