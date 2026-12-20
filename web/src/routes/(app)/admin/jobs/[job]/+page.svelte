<script lang="ts">
	import Pager from '#lib/components/Pager.svelte';
	import State from '#lib/components/State.svelte';
	import Time from '#lib/components/Time.svelte';
	import type { Schemas } from '#lib/api/client.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const triggers = { schedule: 'Schedule', manual: 'Platform admin', history: 'History import' };

	function duration(run: Schemas['JobRun']): string {
		if (!run.started_at || !run.finished_at) return '';
		const seconds = (Date.parse(run.finished_at) - Date.parse(run.started_at)) / 1000;
		return `${seconds.toFixed(1)} s`;
	}
</script>

<svelte:head><title>{data.job} | b3core</title></svelte:head>

<h1>Runs of {data.job}</h1>
{#if data.page.items.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label="Runs" tabindex="0">
		<table>
			<thead>
				<tr>
					<th>Day</th><th>State</th><th>Created</th><th>Duration</th><th>Records</th><th>Cause</th><th>
						Error
					</th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as run (run.id)}
					<tr>
						<td>{run.reference_date}</td>
						<td><State state={run.status} /></td>
						<td><Time at={run.created_at} /></td>
						<td>{duration(run)}</td>
						<td>{run.records ?? ''}</td>
						<td>{triggers[run.trigger]}</td>
						<td class="uri">
							{run.error ?? ''}
							{#if run.run_after && run.attempts}(attempt {run.attempts}, next <Time
									at={run.run_after}
								/>){/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else}
	<p>This job has not run yet. <a href="/admin/jobs">Run it</a></p>
{/if}
<Pager next={data.page.next_cursor} />
