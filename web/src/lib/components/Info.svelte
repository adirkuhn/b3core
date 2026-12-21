<script lang="ts">
	import type { Snippet } from 'svelte';

	// Opens on hover, on focus and on tap; Escape closes it.
	let { label, children }: { label: string; children: Snippet } = $props();
	const id = $props.id();
	let open = $state(false);
	let button = $state<HTMLButtonElement>();
</script>

<span class="info">
	<button
		type="button"
		bind:this={button}
		aria-label={label}
		aria-expanded={open}
		aria-describedby={id}
		onclick={() => (open = !open)}
		onblur={() => (open = false)}
		onkeydown={(e) => {
			if (e.key === 'Escape') {
				open = false;
				button?.blur();
			}
		}}
	>
		i
	</button>
	<span role="tooltip" {id} class={['tip', { open }]}>{@render children()}</span>
</span>

<style>
	.info {
		position: relative;
		display: inline-block;
		vertical-align: middle;
	}
	button {
		display: inline-grid;
		place-items: center;
		position: relative;
		width: 1.35rem;
		height: 1.35rem;
		min-height: 0;
		padding: 0;
		border: 1px solid var(--accent);
		border-radius: 50%;
		background: var(--surface);
		color: var(--accent);
		font:
			italic 600 0.8rem/1 Georgia,
			serif;
		cursor: help;
	}
	/* A finger needs more room than the circle takes. */
	button::after {
		content: '';
		position: absolute;
		inset: -0.6rem;
	}
	.tip {
		position: absolute;
		z-index: 20;
		top: calc(100% + 0.4rem);
		left: -0.5rem;
		display: none;
		width: max-content;
		max-width: min(26rem, 85vw);
		padding: 0.75rem 0.9rem;
		border: 1px solid var(--line);
		border-radius: 6px;
		background: var(--surface);
		color: var(--ink);
		font-size: 0.92rem;
		font-weight: 400;
		line-height: 1.5;
		text-align: left;
		white-space: normal;
		box-shadow: 0 0.5rem 1.5rem rgb(0 0 0 / 0.18);
	}
	.info:hover .tip,
	button:focus-visible + .tip,
	.tip.open {
		display: block;
	}
</style>
