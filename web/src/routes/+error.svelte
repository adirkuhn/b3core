<script lang="ts">
	import { page } from '$app/state';
</script>

<svelte:head><title>Error | b3core</title></svelte:head>

<main class="stack">
	<h1>{page.status === 404 ? 'Page not found' : 'This page cannot be shown'}</h1>
	<p>
		{page.status === 404 ? 'Check the address, or start again from the first page.' : page.error?.message}
	</p>
	<p><a href="/">Go to the first page</a></p>
</main>

<style>
	main {
		padding: 2rem clamp(1rem, 4vw, 3rem);
	}
</style>
