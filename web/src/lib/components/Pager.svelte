<script lang="ts">
	import { page } from '$app/state';

	let { next }: { next?: string | undefined } = $props();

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
		{#if !isFirst}<a href={withCursor(undefined)}>Newest</a>{/if}
		{#if next}<a href={withCursor(next)} rel="next">Older</a>{/if}
	</nav>
{/if}

<style>
	nav {
		display: flex;
		gap: 1.5rem;
	}
</style>
