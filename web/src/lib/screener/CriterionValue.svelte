<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatDecimal, formatPercent } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { fractions, type Criterion } from './screener.ts';

	type Props = { criterion: Criterion; result: Schemas['CriterionResult'] };
	let { criterion, result }: Props = $props();

	const marks = { pass: '✓', fail: '✗', unknown: '?', not_applicable: '–' } as const;
	const text = $derived.by(() => {
		const v = result.value;
		if (result.status === 'not_applicable') return t('screener.na');
		if (v === undefined) return '';
		if (criterion === 'net_debt_to_ebitda' && v < 0) return t('screener.net_cash');
		if (fractions.has(criterion)) return formatPercent(v);
		return t('screener.times', { n: formatDecimal(v) });
	});
</script>

<!-- The mark and its words tell the result, so it is not told by colour alone. -->
<span class={['value', result.status]}>
	<span aria-hidden="true" class="mark">{marks[result.status]}</span>
	{text}
	<span class="reader">{t(`screener.status_${result.status}`)}</span>
</span>

<style>
	.value {
		white-space: nowrap;
		font-variant-numeric: tabular-nums;
	}
	.mark {
		display: inline-block;
		width: 1em;
		font-weight: 600;
	}
	.pass .mark {
		color: var(--rise);
	}
	.fail .mark {
		color: var(--fall);
	}
	.unknown,
	.not_applicable {
		color: var(--muted);
	}
</style>
