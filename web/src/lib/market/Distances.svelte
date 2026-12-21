<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatChange, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { distances } from './today.ts';

	type Props = {
		quote: Schemas['DelayedQuote'];
		levels: { name: string; price: number | undefined }[];
	};
	let { quote, levels }: Props = $props();
	const items = $derived(distances(quote.price, levels));
</script>

{#if items.length}
	<div class="distances">
		<p>{t('today.from', { minutes: quote.delay_minutes, price: formatPrice(quote.price) })}</p>
		<ul>
			{#each items as item, i (i)}
				<li>{item.name} {formatPrice(item.price)} <b>{formatChange(item.change)}</b></li>
			{/each}
		</ul>
	</div>
{/if}

<style>
	.distances {
		display: grid;
		gap: 0.3rem;
	}
	p {
		color: var(--muted);
	}
	ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem 1.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
</style>
