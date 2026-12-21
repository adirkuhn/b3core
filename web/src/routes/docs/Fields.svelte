<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import type { Row } from '#lib/docs/spec.ts';

	let { label, rows }: { label: string; rows: Row[] } = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={label} tabindex="0">
	<table>
		<thead><tr><th>{label}</th><th>{t('docs.type')}</th><th>{t('docs.meaning')}</th></tr></thead>
		<tbody>
			{#each rows as row, i (i)}
				<tr>
					<td style:padding-left="{0.75 + row.depth * 1.25}rem">
						<code>{row.name}</code>{#if !row.required}<span> {t('docs.optional')}</span>{/if}
					</td>
					<td>{row.type}</td>
					<td>{row.text}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>

<style>
	span {
		margin-left: 0.4rem;
		color: var(--muted);
	}
</style>
