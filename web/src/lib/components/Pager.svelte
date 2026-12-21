<script lang="ts">
	import { page } from '$app/state';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	type Props = { next?: string | undefined; first?: string; following?: string };
	let { next, first, following }: Props = $props();

	const isFirst = $derived(!page.url.searchParams.has('cursor'));

	function withCursor(cursor: string | undefined): string {
		const query = new URLSearchParams(page.url.search);
		query.delete('cursor');
		if (cursor) query.set('cursor', cursor);
		return `${page.url.pathname}?${query}`;
	}
</script>

{#if next || !isFirst}
	<nav aria-label={t('components.pages')}>
		{#if !isFirst}<a href={withCursor(undefined)}>{first ?? t('components.newest')}</a>{/if}
		{#if next}<a href={withCursor(next)} rel="next">{following ?? t('components.older')}</a>{/if}
	</nav>
{/if}

<style>
	nav {
		display: flex;
		gap: 1.5rem;
	}
</style>
