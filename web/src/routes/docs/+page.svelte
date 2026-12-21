<script lang="ts">
	import { routesOf } from '#lib/docs/spec.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Route from './Route.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const example = $derived(`curl -H "Authorization: Bearer $B3CORE_KEY" ${location.origin}/api/v1/trades`);
	const errors = [
		['401 NOT_AUTHENTICATED', 'docs.error_auth'],
		['403 READ_ONLY_KEY', 'docs.error_read_only'],
		['403 MARKET_DATA_DISABLED', 'docs.error_market_data'],
		['429 RATE_LIMITED', 'docs.error_rate']
	] as const;
	const codes: Record<string, string> = { remaining: 'RateLimit-Remaining', reset: 'RateLimit-Reset' };

	/** Splits a text at its {placeholders}, which the page shows as code. */
	function parts(text: string): { part: string; code: boolean }[] {
		return text.split(/\{(\w+)\}/).map((part, i) => {
			const code = i % 2 === 1;
			return { part: code ? (codes[part] ?? part) : part, code };
		});
	}
</script>

<svelte:head><title>{t('docs.title')} | b3core</title></svelte:head>

<main class="stack">
	<p><a href="/">b3core</a></p>
	<h1>{t('docs.title')}</h1>
	<p>
		{t('docs.intro_before')} <a href="/account/keys">{t('docs.account_page')}</a>
		{t('docs.intro_after')}
	</p>
	<pre>{example}</pre>
	<p>
		{#each parts(t('docs.times')) as { part, code }, i (i)}{#if code}<code>
					{part}
				</code>{:else}{part}{/if}{/each}
	</p>
	<p><a href="/openapi.json" download data-sveltekit-reload>{t('docs.download')}</a></p>

	<h2>{t('docs.limits')}</h2>
	<p>
		{#each parts(t('docs.limits_text')) as { part, code }, i (i)}{#if code}<code>
					{part}
				</code>{:else}{part}{/if}{/each}
	</p>
	<dl>
		{#each errors as [code, meaning] (code)}<dt><code>{code}</code></dt>
			<dd>{t(meaning)}</dd>{/each}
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
