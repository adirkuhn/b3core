<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { formatPrice } from '#lib/market/format.ts';
	import { formatChange, orders, sparkline } from '#lib/market/workspace.ts';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	const current = $derived(page.params.ticker);
	// The order stays when another asset is chosen.
	const direction = (change = 0) => (change < 0 ? 'fall' : change > 0 ? 'rise' : 'flat');
	const query = $derived(data.order === 'turnover' ? '' : `?order=${data.order}`);
</script>

<div class="workspace">
	<aside aria-label="Assets">
		<div class="order">
			<label for="order" class="reader">Order</label>
			<select id="order" value={data.order} onchange={(e) => goto(`?order=${e.currentTarget.value}`)}>
				{#each orders as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
			</select>
		</div>
		<ul>
			{#each data.assets as asset (asset.ticker)}
				<li>
					<a
						href="/assets/{asset.ticker}{query}"
						aria-current={asset.ticker === current ? 'page' : undefined}
					>
						<span class="who"><b>{asset.ticker}</b><small>{asset.name}</small></span>
						<svg viewBox="0 0 56 18" aria-hidden="true">
							<polyline points={sparkline(asset.closes ?? [], 56, 18)} class={direction(asset.change)} />
						</svg>
						<span class="number">
							{formatPrice(asset.last_bar.close)}
							{#if asset.change !== undefined}
								<small class={direction(asset.change)}>
									{formatChange(asset.change)}
								</small>
							{/if}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	</aside>
	{@render children()}
</div>

<style>
	.workspace {
		display: grid;
		grid-template-columns: 16rem minmax(0, 1fr);
		height: calc(100dvh - 3.2rem);
	}
	aside {
		display: flex;
		flex-direction: column;
		min-height: 0;
		background: var(--surface);
		border-right: 1px solid var(--line);
	}
	.order {
		padding: 0.5rem 0.75rem;
		border-bottom: 1px solid var(--line);
	}
	select {
		width: 100%;
	}
	ul {
		flex: 1;
		margin: 0;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	a {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 3.5rem auto;
		align-items: center;
		gap: 0.5rem;
		padding: 0.35rem 0.75rem;
		color: var(--ink);
		text-decoration: none;
		border-left: 3px solid transparent;
	}
	a:hover {
		background: var(--paper);
	}
	a[aria-current] {
		background: var(--band);
		border-left-color: var(--accent);
	}
	.who {
		display: grid;
		min-width: 0;
	}
	small {
		display: block;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		color: var(--muted);
		font-size: 0.75rem;
	}
	.number {
		text-align: right;
	}
	small.rise {
		color: var(--rise);
	}
	small.fall {
		color: var(--fall);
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
		.workspace {
			display: block;
			height: auto;
		}
		aside {
			border-right: 0;
			border-bottom: 1px solid var(--line);
		}
		ul {
			display: flex;
			overflow-x: auto;
		}
		a {
			min-width: 10rem;
			grid-template-columns: minmax(0, 1fr) auto;
		}
		svg {
			display: none;
		}
	}
</style>
