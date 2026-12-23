<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	const action = new Action();
	let files = $state<FileList>();
	let result = $state<Schemas['PortfolioImportResult']>();
	const kinds = {
		trades: 'portfolio.kind_trades',
		movements: 'portfolio.kind_movements'
	} as const satisfies Record<Schemas['PortfolioFileKind'], string>;

	function reason(row: Schemas['PortfolioSkippedRow']): string {
		switch (row.reason) {
			case 'not_a_share':
				return t('portfolio.reason_not_a_share');
			case 'settlement':
				return t('portfolio.reason_settlement');
			case 'unhandled':
				return t('portfolio.reason_unhandled', { detail: row.detail ?? '' });
			case 'unreadable':
				return t('portfolio.reason_unreadable');
		}
	}

	function send(event: SubmitEvent) {
		event.preventDefault();
		const file = files?.[0];
		if (!file) return;
		const form = new FormData();
		form.append('file', file);
		result = undefined;
		return action.run(async () => {
			result = await call(
				api.POST('/api/v1/portfolio/imports', { body: { file: '' }, bodySerializer: () => form })
			);
			files = undefined;
			await invalidateAll();
		});
	}
</script>

<form onsubmit={send}>
	<label>
		{t('portfolio.file')}
		<input
			type="file"
			accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
			bind:files
		/>
	</label>
	<button type="submit" disabled={action.busy || !files?.length}>{t('portfolio.import')}</button>
</form>
<Notice error={action.error} />
{#if result}
	<p role="status">
		{t('portfolio.imported', {
			added: formatWhole(result.import.added),
			rows: formatWhole(result.import.rows),
			skipped: formatWhole(result.import.skipped),
			kind: t(kinds[result.import.kind])
		})}
	</p>
	{#if result.skipped_rows.length}
		<details>
			<summary>{t('portfolio.skipped_rows')}</summary>
			<ul>
				{#each result.skipped_rows as row (row.row)}
					<li>{t('portfolio.row', { row: formatWhole(row.row) })}: {reason(row)}</li>
				{/each}
			</ul>
		</details>
	{/if}
{/if}

<style>
	form {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.75rem;
		margin-bottom: 0.75rem;
	}
	label {
		display: grid;
		gap: 0.25rem;
		font-weight: 600;
	}
	input {
		font-weight: normal;
		max-width: 100%;
	}
	details {
		margin-top: 0.5rem;
	}
</style>
