<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Time from './Time.svelte';

	let { outbox, openLetters }: { outbox: Schemas['OutboxSummary']; openLetters: number | string } = $props();
</script>

<ol>
	<li>
		<strong>{formatWhole(outbox.pending)}</strong>
		<span>{t('components.waiting_delivery')}</span>
		{#if outbox.oldest_pending_at}<small>
				{t('components.oldest_from')}
				<Time at={outbox.oldest_pending_at} />
			</small>{/if}
	</li>
	<li>
		<strong>{formatWhole(outbox.published)}</strong>
		<span>{t('components.delivered')}</span>
	</li>
	<li class={{ attention: openLetters !== 0 }}>
		<strong>{openLetters}</strong>
		<span>{t('components.failed_open')}</span>
		{#if openLetters !== 0}<a href="/admin/dead-letters?status=open">
				{t('components.resolve_failures')}
			</a>{/if}
	</li>
</ol>

<style>
	ol {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0.25rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		--tip: 1.25rem;
		display: grid;
		align-content: start;
		gap: 0.1rem;
		min-height: 8.5rem;
		padding: 1rem 2rem 1rem calc(var(--tip) + 1rem);
		background: var(--band);
		clip-path: polygon(
			0 0,
			calc(100% - var(--tip)) 0,
			100% 50%,
			calc(100% - var(--tip)) 100%,
			0 100%,
			var(--tip) 50%
		);
	}
	li:first-child {
		padding-left: 1.25rem;
		clip-path: polygon(0 0, calc(100% - var(--tip)) 0, 100% 50%, calc(100% - var(--tip)) 100%, 0 100%);
	}
	li:last-child {
		clip-path: polygon(0 0, 100% 0, 100% 100%, 0 100%, var(--tip) 50%);
	}
	strong {
		font-size: 2.25rem;
		font-weight: 600;
		line-height: 1.1;
		font-stretch: 85%;
	}
	small {
		color: var(--muted);
	}
	.attention {
		background: var(--warn-tint);
	}
	.attention strong {
		color: var(--warn);
	}
	@media (max-width: 45rem) {
		ol {
			grid-template-columns: 1fr;
		}
		li,
		li:first-child,
		li:last-child {
			min-height: 0;
			padding: 0.75rem 1rem;
			clip-path: none;
		}
	}
</style>
