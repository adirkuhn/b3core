<script lang="ts">
	import type { Snippet } from 'svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	let { title, children }: { title: string; children: Snippet } = $props();
</script>

<svelte:head><title>{title} | b3core</title></svelte:head>

<main>
	<div class="stack">
		<h1>{title}</h1>
		{@render children()}
	</div>
	<aside>
		<p class="name">b3core</p>
		<p>{t('components.tagline')}</p>
	</aside>
</main>

<style>
	main {
		display: grid;
		grid-template-columns: minmax(0, 34rem) 1fr;
		min-height: 100dvh;
	}
	.stack {
		align-content: center;
		padding: 2rem clamp(1rem, 5vw, 4rem);
	}
	aside {
		display: grid;
		align-content: center;
		padding: 2rem 2rem 2rem clamp(4rem, 14vw, 12rem);
		background: light-dark(#0a5c63, #1e383c);
		color: #f2f6f6;
		clip-path: polygon(0 0, 100% 0, 100% 100%, 0 100%, clamp(2rem, 9vw, 8rem) 50%);
	}
	.name {
		font-size: clamp(2.5rem, 6vw, 5rem);
		font-weight: 700;
		font-stretch: 115%;
		line-height: 1.1;
	}
	@media (max-width: 50rem) {
		main {
			grid-template-columns: 1fr;
			grid-template-rows: auto 1fr;
		}
		.stack {
			align-content: start;
		}
		aside {
			order: -1;
			padding: 1.25rem 1rem;
			clip-path: none;
		}
		.name {
			font-size: 1.75rem;
		}
	}
</style>
