<script lang="ts">
	import { formatDay, formatDecimal, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Pager from '#lib/components/Pager.svelte';
	import State from '#lib/components/State.svelte';
	import Time from '#lib/components/Time.svelte';
	import type { Schemas } from '#lib/api/client.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const triggers = {
		schedule: 'admin.trigger_schedule',
		manual: 'admin.trigger_manual',
		history: 'admin.trigger_history'
	} as const;

	function duration(run: Schemas['JobRun']): string {
		if (!run.started_at || !run.finished_at) return '';
		const seconds = (Date.parse(run.finished_at) - Date.parse(run.started_at)) / 1000;
		return t('admin.seconds', { n: formatDecimal(seconds) });
	}
</script>

<svelte:head><title>{data.job} | b3core</title></svelte:head>

<h1>{t('admin.runs_of', { job: data.job })}</h1>
{#if data.page.items.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={t('admin.runs')} tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('admin.day')}</th><th>{t('admin.state')}</th><th>{t('admin.created')}</th><th>
						{t('admin.duration')}
					</th><th>{t('admin.records')}</th><th>{t('admin.cause')}</th><th>{t('admin.error')}</th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as run (run.id)}
					<tr>
						<td>{formatDay(run.reference_date)}</td>
						<td><State state={run.status} /></td>
						<td><Time at={run.created_at} /></td>
						<td>{duration(run)}</td>
						<td>{run.records === undefined ? '' : formatWhole(run.records)}</td>
						<td>{t(triggers[run.trigger])}</td>
						<td class="detail">
							{run.error ?? ''}
							{#if run.run_after && run.attempts}{t('admin.attempt_next', { n: run.attempts })}
								<Time at={run.run_after} />){/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else}
	<p>{t('admin.never_run')} <a href="/admin/jobs">{t('admin.run_it')}</a></p>
{/if}
<Pager next={data.page.next_cursor} />

<style>
	.detail {
		min-width: 14rem;
		overflow-wrap: anywhere;
		color: var(--muted);
	}
</style>
