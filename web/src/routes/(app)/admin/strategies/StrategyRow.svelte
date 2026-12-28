<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { chosen, nameOf } from './catalog.ts';

	let { strategy }: { strategy: Schemas['CatalogStrategy'] } = $props();
	const action = new Action();
	const name = $derived(nameOf(strategy));
	const id = $derived(`strategy-${strategy.structure}`);

	// A strategy an admin built is turned on or off with the rest of it.
	const toggle = () =>
		action.run(async () => {
			const params = { path: { strategy: strategy.structure } };
			const c = strategy.custom;
			await call(
				c
					? api.PUT('/api/v1/admin/strategies/{strategy}', {
							params,
							body: {
								name: c.name,
								description: c.description,
								enabled: !strategy.enabled,
								template: c.template
							}
						})
					: api.PUT('/api/v1/admin/strategies/{strategy}/config', {
							params,
							body: { enabled: !strategy.enabled, parameters: chosen(strategy) }
						})
			);
			await invalidateAll();
		});
</script>

<li class={{ off: !strategy.enabled }}>
	<input
		type="checkbox"
		{id}
		checked={strategy.enabled}
		disabled={action.busy}
		aria-label={t('strategies.suggest', { name })}
		onchange={toggle}
	/>
	<a class="name" href="/admin/strategies/{strategy.structure}">{name}</a>
	{#if strategy.unlimited_loss}<span class="tag risk">{t('strategies.unlimited_loss')}</span>{/if}
	{#if strategy.configured}<span class="tag">{t('strategies.tuned')}</span>{/if}
	{#if !strategy.enabled}<span class="tag">{t('strategies.off')}</span>{/if}
	{#if action.error}<p class="error" role="alert">{action.error}</p>{/if}
</li>

<style>
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.75rem;
		padding: 0.55rem 0;
		border-bottom: 1px solid var(--line);
	}
	li.off .name {
		color: var(--muted);
	}
	input {
		width: 1.1rem;
		height: 1.1rem;
		accent-color: var(--accent);
	}
	.tag {
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--line);
		border-radius: 999px;
		color: var(--muted);
		font-size: 0.8rem;
	}
	.risk {
		border-color: var(--down, #c0392b);
		color: var(--down, #c0392b);
	}
	.error {
		flex-basis: 100%;
		margin: 0;
		color: var(--down, #c0392b);
	}
</style>
