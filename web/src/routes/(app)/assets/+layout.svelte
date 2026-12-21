<script lang="ts">
	import { page } from '$app/state';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatChange, formatPrice } from '#lib/i18n/format.ts';
	import { kinds, orders, sparkline } from '#lib/market/workspace.ts';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	const current = $derived(page.params.ticker);
	const direction = (change = 0) => (change < 0 ? 'fall' : change > 0 ? 'rise' : 'flat');

	// The filters stay when another asset is chosen.
	function query(order: string, kind: string): string {
		const q = new URLSearchParams();
		if (order !== 'turnover') q.set('order', order);
		if (kind !== 'all') q.set('kind', kind);
		const text = q.toString();
		return text ? `?${text}` : '';
	}
	const base = $derived(current ? `/assets/${current}` : '/assets');
</script>

<div class="filters">
	<div class="wrap">
		<div class="choices">
			<nav class="seg" aria-label={t('list.order')}>
				{#each orders as o (o.value)}
					<a
						href="{base}{query(o.value, data.kind)}"
						aria-current={data.order === o.value ? 'true' : undefined}
					>
						{t(o.label)}
					</a>
				{/each}
			</nav>
			<nav class="seg" aria-label={t('list.kind')}>
				{#each kinds as k (k.value)}
					<a
						href="{base}{query(data.order, k.value)}"
						aria-current={data.kind === k.value ? 'true' : undefined}
					>
						{t(k.label)}
					</a>
				{/each}
			</nav>
		</div>
		<ul class="strip" aria-label={t('list.label')}>
			{#each data.assets as asset (asset.ticker)}
				<li>
					<a
						href="/assets/{asset.ticker}{query(data.order, data.kind)}"
						aria-current={asset.ticker === current ? 'page' : undefined}
						title={asset.name}
					>
						<b>{asset.ticker}</b>
						<span class="number">
							{formatPrice(asset.last_bar.close)}
							{#if asset.change !== undefined}
								<small class={direction(asset.change)}>{formatChange(asset.change)}</small>
							{/if}
						</span>
						<svg viewBox="0 0 56 18" aria-hidden="true">
							<polyline points={sparkline(asset.closes ?? [], 56, 18)} class={direction(asset.change)} />
						</svg>
					</a>
				</li>
			{/each}
		</ul>
	</div>
</div>
{@render children()}

<style>
	.filters {
		background: var(--surface);
		border-bottom: 1px solid var(--line);
	}
	.wrap {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.5rem;
		max-width: 96rem;
		margin: 0 auto;
		padding: 0.9rem 1.5rem;
	}
	.choices {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem 1.5rem;
		min-width: 0;
	}
	.seg {
		display: inline-flex;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		max-width: 100%;
		overflow-x: auto;
		scrollbar-width: none;
	}
	.seg a {
		flex: none;
	}
	.seg a {
		padding: 0.4rem 0.85rem;
		border-right: 1px solid var(--line);
		color: var(--ink);
		text-decoration: none;
		white-space: nowrap;
	}
	.seg a:last-child {
		border-right: 0;
	}
	.seg a[aria-current] {
		background: var(--accent);
		color: var(--on-accent);
		font-weight: 600;
	}
	.strip {
		display: flex;
		flex: 1 1 100%;
		gap: 0.6rem;
		margin: 0;
		padding: 0 0 0.35rem;
		overflow-x: auto;
		list-style: none;
		scrollbar-width: thin;
	}
	.strip a {
		display: grid;
		grid-template-columns: auto auto;
		grid-template-rows: auto auto;
		align-items: center;
		gap: 0.1rem 0.75rem;
		min-width: 9.5rem;
		padding: 0.4rem 0.7rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--paper);
		color: var(--ink);
		text-decoration: none;
	}
	.strip a[aria-current] {
		border-color: var(--accent);
		background: var(--band);
		box-shadow: inset 0 -3px 0 var(--accent);
	}
	.strip b {
		font-weight: 650;
	}
	.number {
		grid-row: span 2;
		text-align: right;
	}
	small {
		display: block;
		font-size: 0.85rem;
	}
	small.rise {
		color: var(--rise-text);
	}
	small.fall {
		color: var(--fall-text);
	}
	svg {
		width: 56px;
		height: 18px;
	}
	polyline {
		fill: none;
		stroke-width: 1.5;
		stroke: var(--rise);
	}
	polyline.fall {
		stroke: var(--fall);
	}
	polyline.flat {
		stroke: var(--muted);
	}
	@media (max-width: 62rem) {
		.wrap {
			gap: 0.6rem;
			padding: 0.6rem 1rem;
		}
		/* One row that scrolls, so that the chart starts higher. */
		.choices {
			flex-wrap: nowrap;
			gap: 0.6rem;
			overflow-x: auto;
			scrollbar-width: none;
		}
		.seg {
			flex: none;
			max-width: none;
		}
	}
</style>
