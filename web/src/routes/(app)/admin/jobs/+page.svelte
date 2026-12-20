<script lang="ts">
	import State from '#lib/components/State.svelte';
	import Time from '#lib/components/Time.svelte';
	import type { PageProps } from './$types';
	import RunForm from './RunForm.svelte';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Jobs | b3core</title></svelte:head>

<h1>Jobs</h1>
<p>Imports of market data. Set their times on the <a href="/admin/settings">settings page</a>.</p>
{#each data.jobs as job (job.name)}
	<article>
		<div>
			<h2><a href="/admin/jobs/{job.name}">{job.name}</a></h2>
			<p class="hint">{job.description}</p>
			{#if job.last_run}
				<p>
					<State state={job.last_run.status} /> for {job.last_run.reference_date},
					<Time at={job.last_run.finished_at ?? job.last_run.started_at ?? job.last_run.created_at} />
				</p>
			{:else}
				<p>Has not run yet</p>
			{/if}
		</div>
		<div class="stack"><RunForm job={job.name} /></div>
	</article>
{/each}

<style>
	article {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 1rem 2rem;
		padding-block: 1rem;
		border-top: 1px solid var(--line);
	}
	.stack {
		width: auto;
		gap: 0.75rem;
	}
</style>
