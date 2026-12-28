<script lang="ts">
	import { isKey, t } from '#lib/i18n/i18n.svelte.ts';
	import { nameOf } from '../catalog.ts';
	import StrategyForm from './StrategyForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const name = $derived(nameOf(data.strategy));
	const help = $derived.by(() => {
		const key = `structure.${data.strategy.structure}.help`;
		return isKey(key) ? t(key) : '';
	});
</script>

<svelte:head><title>{name} | {t('admin.strategies')} | b3core</title></svelte:head>

<p><a href="/admin/strategies">{t('strategies.back')}</a></p>
<h1>{name}</h1>
<p class="meta">
	{t(`strategies.family.${data.strategy.family}`)}
	{#if data.strategy.unlimited_loss}· <strong>{t('strategies.unlimited_loss')}</strong>{/if}
</p>
{#if help}<p class="intro">{help}</p>{/if}

<h2>{t('strategies.parameters')}</h2>
<p class="intro">{t('strategies.parameters_intro')}</p>
<StrategyForm strategy={data.strategy} />

<style>
	.intro {
		max-width: 66ch;
		line-height: 1.5;
	}
	.meta {
		color: var(--muted);
	}
	h2 {
		margin-top: 2rem;
		font-size: 1.35rem;
	}
</style>
