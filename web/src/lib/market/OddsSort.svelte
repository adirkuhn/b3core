<script lang="ts" generics="T extends 'theoretical' | 'historical' | 'chart' | 'newest'">
	import { t } from '#lib/i18n/i18n.svelte.ts';

	type Props = {
		id: string;
		value: T;
		options: readonly T[];
		/** Without it, the choice submits its form, which carries the name. */
		onchange?: (value: T) => void;
		name?: string;
	};
	let { id, value, options, onchange, name }: Props = $props();
</script>

<span class="sort">
	<label for={id}>{t('odds.label')}</label>
	<select
		{id}
		{name}
		{value}
		onchange={(e) => {
			const chosen = options.find((o) => o === e.currentTarget.value);
			if (onchange && chosen) onchange(chosen);
			else e.currentTarget.form?.requestSubmit();
		}}
	>
		{#each options as option (option)}
			<option value={option}>{t(`odds.${option}`)}</option>
		{/each}
	</select>
</span>

<style>
	.sort {
		display: inline-flex;
		gap: 0.5rem;
		align-items: center;
	}
	select {
		width: auto;
	}
</style>
