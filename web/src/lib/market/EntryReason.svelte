<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPrice } from '#lib/i18n/format.ts';
	import { i18n, t } from '#lib/i18n/i18n.svelte.ts';
	import { conditionLabel, conditionValue, entryConditions, signsToFollow, wantedSide } from './evidence.ts';
	import { checkNotes } from './explain.ts';

	let { outlook, breakevens }: { outlook: Schemas['Outlook']; breakevens: number[] } = $props();

	const id = $props.id();
	const evidence = $derived(outlook.evidence);
	const conditions = $derived(entryConditions(outlook));
	const signs = $derived(signsToFollow(outlook));
	// The conditions already tell the side of the 20-day average.
	const checks = $derived(
		evidence
			? checkNotes(evidence, evidence.close).filter((c) => !conditions.length || c.name !== 'beyond_sma20')
			: []
	);
	const watch = $derived(signs.length ? evidence?.watch : undefined);
	const list = $derived(
		new Intl.ListFormat(i18n.locale, { type: 'conjunction' }).format(breakevens.map(formatPrice))
	);
</script>

{#if evidence}
	<div class="reason">
		{#if conditions.length}
			<section>
				<h4 id="{id}-rules">{t(outlook.now ? 'reason.allowed' : 'reason.missing')}</h4>
				{#if evidence.price !== evidence.close}
					<p class="hint">
						{t('reason.live', { price: formatPrice(evidence.price), close: formatPrice(evidence.close) })}
					</p>
				{/if}
				<table aria-labelledby="{id}-rules">
					<thead>
						<tr>
							<th scope="col">{t('reason.rule')}</th>
							<th scope="col" class="number">{t('reason.now')}</th>
							<th scope="col" class="number">{t('reason.met')}</th>
						</tr>
					</thead>
					<tbody>
						{#each conditions as c (c.name)}
							<tr>
								<th scope="row">{conditionLabel(c)}</th>
								<td class="value">{conditionValue(c)}</td>
								<td class={['number', { no: !c.met }]}>{t(c.met ? 'reason.yes' : 'reason.no')}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</section>
		{/if}
		{#if checks.length}
			<section>
				<h4 id="{id}-checks">{t('reason.checks')}</h4>
				<table aria-labelledby="{id}-checks">
					<thead>
						<tr>
							<th scope="col">{t('reason.sign')}</th>
							<th scope="col" class="number">{t('reason.agrees')}</th>
						</tr>
					</thead>
					<tbody>
						{#each checks as c (c.name)}
							<tr>
								<th scope="row">{c.label}<small>{c.text}</small></th>
								<td class={['number', { no: !c.supports }]}>{t(c.supports ? 'reason.yes' : 'reason.no')}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</section>
		{/if}
		{#if signs.length}
			<section>
				<h4 id="{id}-follow">{t('reason.follow')}</h4>
				<table aria-labelledby="{id}-follow">
					<thead>
						<tr>
							<th scope="col">{t('reason.sign')}</th>
							<th scope="col" class="number">{t('reason.now')}</th>
							<th scope="col" class="number">{t('reason.stronger')}</th>
						</tr>
					</thead>
					<tbody>
						{#each signs as s (s.key)}
							<tr>
								<th scope="row">{s.name}</th>
								<td class="value">{s.now}</td>
								<td class="value">{s.stronger}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</section>
		{/if}
		{#if watch}
			<p>
				{#if watch.stop !== undefined}
					{t(wantedSide(outlook) === 'up' ? 'reason.give_up_below' : 'reason.give_up_above', {
						price: formatPrice(watch.stop)
					})}
				{/if}
				{#if watch.history?.episodes}
					{t('reason.history', { target: watch.history.target, episodes: watch.history.episodes })}
				{/if}
			</p>
		{/if}
		<p>
			{t('reason.chart_only')}
			{#if breakevens.length}{t('reason.breakevens', { prices: list })}{/if}
		</p>
	</div>
{/if}

<style>
	.reason {
		display: grid;
		gap: 1rem;
		padding: 0.85rem;
		border-radius: var(--radius);
		background: var(--surface);
	}
	h4 {
		margin: 0 0 0.25rem;
		font-size: 1rem;
	}
	th,
	td {
		padding: 0.45rem 0.5rem 0.45rem 0;
	}
	th[scope='row'] {
		color: inherit;
		font-weight: 400;
		white-space: normal;
	}
	small {
		display: block;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.value {
		text-align: right;
	}
	.number {
		font-weight: 600;
	}
	.no {
		color: var(--fall-text);
	}
</style>
