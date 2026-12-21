<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { goto } from '$app/navigation';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { formatPrice } from './format.ts';
	import { rankMatches } from './workspace.ts';

	let input: HTMLInputElement;
	let text = $state('');
	let found = $state<Schemas['Asset'][]>([]);
	let active = $state(0);
	let timer: ReturnType<typeof setTimeout> | undefined;

	// "/" finds an asset from anywhere, unless the reader is typing.
	function onkey(event: KeyboardEvent) {
		const target = event.target as HTMLElement;
		if (event.key !== '/' || target.closest('input, textarea, select, [contenteditable]')) return;
		event.preventDefault();
		input.focus();
	}

	function search() {
		clearTimeout(timer);
		const query = text.trim();
		if (!query) {
			found = [];
			return;
		}
		timer = setTimeout(async () => {
			const page = await call(api.GET('/api/v1/assets', { params: { query: { search: query, limit: 20 } } }));
			if (text.trim() === query) {
				found = rankMatches(page.items, query);
				active = 0;
			}
		}, 150);
	}

	async function open(asset: Schemas['Asset'] | undefined) {
		if (!asset) return;
		text = '';
		found = [];
		input.blur();
		await goto(`/assets/${asset.ticker}`);
	}

	function onkeydown(event: KeyboardEvent) {
		if (event.key === 'ArrowDown') active = Math.min(active + 1, found.length - 1);
		else if (event.key === 'ArrowUp') active = Math.max(active - 1, 0);
		else if (event.key === 'Enter') void open(found[active]);
		else if (event.key === 'Escape') found = [];
		else return;
		event.preventDefault();
	}
</script>

<svelte:window onkeydown={onkey} />

<div class="search" role="search">
	<input
		bind:this={input}
		bind:value={text}
		oninput={search}
		{onkeydown}
		onblur={() => setTimeout(() => (found = []), 150)}
		type="search"
		maxlength="50"
		placeholder={t('search.placeholder')}
		aria-label={t('search.label')}
		role="combobox"
		aria-expanded={found.length > 0}
		aria-controls="found"
		aria-activedescendant={found.length ? `found-${active}` : undefined}
		autocomplete="off"
	/>
	{#if found.length}
		<ul id="found" role="listbox" aria-label={t('list.label')}>
			{#each found as asset, i (asset.ticker)}
				<li id="found-{i}" role="option" aria-selected={i === active}>
					<button type="button" tabindex="-1" onmousedown={() => open(asset)}>
						<b>{asset.ticker}</b>
						<span>{asset.name}</span>
						<span class="number">{formatPrice(asset.last_bar.close)}</span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.search {
		position: relative;
		width: min(22rem, 100%);
	}
	input {
		width: 100%;
	}
	ul {
		position: absolute;
		z-index: 10;
		top: calc(100% + 0.25rem);
		left: 0;
		right: 0;
		margin: 0;
		padding: 0.25rem 0;
		list-style: none;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		box-shadow: 0 0.5rem 1.5rem rgb(0 0 0 / 0.15);
	}
	button {
		display: grid;
		grid-template-columns: 4.5rem 1fr auto;
		gap: 0.5rem;
		width: 100%;
		padding: 0.4rem 0.75rem;
		border: 0;
		background: none;
		color: var(--ink);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	[aria-selected='true'] button,
	button:hover {
		background: var(--band);
	}
	span {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		color: var(--muted);
	}
</style>
