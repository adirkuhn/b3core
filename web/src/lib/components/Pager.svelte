<script lang="ts">
	import { page } from '$app/state';

	type Props = { next?: string | undefined; first?: string; following?: string };
	let { next, first = 'Newest', following = 'Older' }: Props = $props();

	const isFirst = $derived(!page.url.searchParams.has('cursor'));

	function withCursor(cursor: string | undefined): string {
		const query = new URLSearchParams(page.url.search);
		query.delete('cursor');
		if (cursor) query.set('cursor', cursor);
		return `${page.url.pathname}?${query}`;
	}
</script>

{#if next || !isFirst}
	<nav aria-label="Pages">
		{#if !isFirst}<a href={withCursor(undefined)}>{first}</a>{/if}
		{#if next}<a href={withCursor(next)} rel="next">{following}</a>{/if}
	</nav>
{/if}

<style>
	nav {
		display: flex;
		gap: 1.5rem;
	}
</style>
