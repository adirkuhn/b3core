<script lang="ts">
	type Tab = { href: string; label: string; value: string | undefined };
	let { label, tabs, current }: { label: string; tabs: Tab[]; current: string | undefined } = $props();
	let nav = $state<HTMLElement>();

	// On a small screen the current tab may be past the edge.
	$effect(() => {
		void current;
		const tab = nav?.querySelector<HTMLElement>('[aria-current]');
		if (nav && tab)
			nav.scrollLeft = tab.offsetLeft - nav.offsetLeft - (nav.clientWidth - tab.clientWidth) / 2;
	});
</script>

<nav class="tabs" bind:this={nav} aria-label={label}>
	{#each tabs as tab (tab.href)}
		<a href={tab.href} aria-current={tab.value === current ? 'page' : undefined}>{tab.label}</a>
	{/each}
</nav>
