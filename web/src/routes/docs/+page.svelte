<script lang="ts">
	import { routesOf } from '#lib/docs/spec.ts';
	import Route from './Route.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const example = $derived(`curl -H "Authorization: Bearer $B3CORE_KEY" ${location.origin}/api/v1/trades`);
	const errors = [
		['401 NOT_AUTHENTICATED', 'The key is wrong, has expired or was revoked.'],
		['403 READ_ONLY_KEY', 'The key has read access, but the request changes data.'],
		['403 MARKET_DATA_DISABLED', 'This platform does not give prices of B3 to programs.'],
		['429 RATE_LIMITED', 'Wait for the seconds in Retry-After.']
	] as const;
</script>

<svelte:head><title>API reference | b3core</title></svelte:head>

<main class="stack">
	<p><a href="/">b3core</a></p>
	<h1>API reference</h1>
	<p>
		Create a key on your <a href="/account/keys">account page</a> and send it with each request. Keep it on a server:
		web pages of other sites cannot call this API.
	</p>
	<pre>{example}</pre>
	<p>
		Times are in UTC and days are trading days in São Paulo. A list ends when <code>next_cursor</code> is
		missing. Send it as <code>cursor</code> to get the next page. Ignore fields that you do not know, because new
		ones may be added.
	</p>
	<p><a href="/openapi.json" download data-sveltekit-reload>Download the OpenAPI 3.1 contract</a></p>

	<h2>Limits and errors</h2>
	<p>
		<code>RateLimit-Remaining</code> says how many requests you have left, and <code>RateLimit-Reset</code> in
		how many seconds you get new ones. Errors have a <code>code</code> for your program and a
		<code>request_id</code> for questions.
	</p>
	<dl>
		{#each errors as [code, meaning] (code)}<dt><code>{code}</code></dt>
			<dd>{meaning}</dd>{/each}
	</dl>

	{#each data.spec.tags as tag (tag.name)}
		<section>
			<h2>{tag.name.charAt(0).toUpperCase() + tag.name.slice(1)}</h2>
			<p>{tag.description}.</p>
			{#each routesOf(data.spec, tag.name) as route (route.operation.operationId)}
				<Route spec={data.spec} {route} />
			{/each}
		</section>
	{/each}
</main>

<style>
	main {
		max-width: 70rem;
		margin-inline: auto;
		padding: 1.5rem 1rem 4rem;
	}
	pre {
		margin: 0;
		padding: 0.75rem 1rem;
		overflow-x: auto;
		background: var(--band);
		border-radius: var(--radius);
	}
	section {
		padding-top: 1rem;
	}
	section p {
		margin-block: 0.25rem 0.75rem;
	}
</style>
