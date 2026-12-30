<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatTime } from '#lib/i18n/format.ts';
	import { formatPrice } from '#lib/market/format.ts';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import { liveCard } from './live.ts';

	let {
		ideas,
		spreads,
		quote,
		chosen,
		onchoose
	}: {
		ideas: Schemas['LiveIdeas'];
		/** The spreads of the options over the minutes kept, to tell a thin book. */
		spreads?: Map<string, Schemas['SpreadStat']> | undefined;
		quote?: Schemas['DelayedQuote'] | undefined;
		/** The id of the idea drawn on the chart. */
		chosen?: string | undefined;
		onchoose?: (card: Schemas['Suggestion']) => void;
	} = $props();
	const cards = $derived(
		ideas.items.map((idea, i) => ({ card: liveCard(idea, i, ideas.quoted_at), priced: idea.priced }))
	);
</script>

<section class="live" aria-labelledby="live-ideas">
	<h3 id="live-ideas">{t('live.title', { time: formatTime(ideas.quoted_at) })}</h3>
	<p class="hint">{t('live.hint', { spot: formatPrice(ideas.spot) })}</p>
	<div class="ideas">
		{#each cards as { card, priced } (card.id)}
			<SuggestionCard
				suggestion={card}
				{quote}
				live={{ priced, spreads, spot: ideas.spot, quotedAt: ideas.quoted_at }}
				chosen={chosen === card.id}
				onchoose={onchoose && (() => onchoose(card))}
			/>
		{:else}
			<p>{t('live.none')}</p>
		{/each}
	</div>
</section>

<style>
	.live {
		display: grid;
		gap: 1rem;
	}
	.ideas {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 32rem), 1fr));
		gap: 1.25rem;
	}
</style>
