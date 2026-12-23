<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { tier } from './screener.ts';

	let { evaluation }: { evaluation: Schemas['Evaluation'] } = $props();
	const level = $derived(tier(evaluation));
</script>

<span class={['badge', level]}>
	<strong>{t(`screener.tier_${level}`)}</strong>
	{t('screener.score_of', { score: String(evaluation.score), applicable: String(evaluation.applicable) })}
</span>

<style>
	.badge {
		display: inline-flex;
		gap: 0.35rem;
		align-items: baseline;
		white-space: nowrap;
		padding: 0.1rem 0.5rem;
		border-radius: 999px;
		border: 1px solid var(--line);
		font-size: 0.85rem;
	}
	.top {
		border-color: var(--rise);
	}
	.top strong {
		color: var(--rise);
	}
	.avoid strong {
		color: var(--fall);
	}
</style>
