<script lang="ts">
	import { answerOf, limitsOf, resolve, rowsOf, typeOf, type Route, type Spec } from '#lib/docs/spec.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Fields from './Fields.svelte';

	let { spec, route }: { spec: Spec; route: Route } = $props();
	const operation = $derived(route.operation);
	const parameters = $derived(
		(operation.parameters ?? [])
			.map((p) => resolve(spec, p))
			.map((p) => {
				const schema = resolve(spec, p.schema);
				const text = [p.description, limitsOf(schema)].filter(Boolean).join('. ');
				return { name: p.name, depth: 0, type: typeOf(spec, schema), required: p.required ?? false, text };
			})
	);
	const body = $derived(operation.requestBody?.content?.['application/json']?.schema);
	const answer = $derived(answerOf(spec, operation));
</script>

<details id={operation.operationId}>
	<summary>
		<code><b>{route.method}</b> {route.path}</code>
		<span>{operation.summary}</span>
	</summary>
	<div class="stack">
		{#if operation.description}<p>{operation.description}</p>{/if}
		{#if parameters.length}<Fields label={t('docs.parameter')} rows={parameters} />{/if}
		{#if body}<Fields label={t('docs.body')} rows={rowsOf(spec, body)} />{/if}
		{#if answer.schema}
			<Fields label={t('docs.answer', { status: answer.status })} rows={rowsOf(spec, answer.schema)} />
		{:else}
			<p>{t('docs.no_body', { status: answer.status })}</p>
		{/if}
	</div>
</details>

<style>
	details {
		border-top: 1px solid var(--line);
	}
	summary {
		display: grid;
		grid-template-columns: 0.75rem minmax(0, 25rem) minmax(0, 1fr);
		gap: 0.1rem 1rem;
		padding-block: 0.7rem;
		cursor: pointer;
	}
	summary::before {
		content: '+';
		color: var(--muted);
	}
	details[open] summary::before {
		content: '−';
	}
	summary code {
		overflow-wrap: anywhere;
		color: var(--accent);
	}
	@media (max-width: 45rem) {
		summary {
			grid-template-columns: 0.75rem 1fr;
		}
		summary span {
			grid-column: 2;
		}
	}
	.stack {
		padding-block: 0.25rem 1.5rem;
	}
</style>
