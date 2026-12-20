<script lang="ts">
	import { goto } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import { messageFor } from '#lib/api/messages.ts';
	import Gate from '#lib/components/Gate.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import type { PageProps } from './$types';

	let { data }: Pick<PageProps, 'data'> = $props();
	let email = $state('');
	let password = $state('');
	const action = new Action();
	const error = $derived(action.error || (data.errorCode && !action.busy ? messageFor(data.errorCode) : ''));

	function logIn(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.POST('/api/v1/session', { body: { email, password } }));
			await goto('/', { invalidateAll: true });
		});
	}
</script>

<Gate title="Log in">
	<Notice {error} />
	<form class="stack" onsubmit={logIn}>
		<div class="field">
			<label for="email">Email</label>
			<input id="email" type="email" autocomplete="username" required maxlength="254" bind:value={email} />
		</div>
		<div class="field">
			<label for="password">Password</label>
			<input
				id="password"
				type="password"
				autocomplete="current-password"
				required
				maxlength="512"
				bind:value={password}
			/>
		</div>
		<button type="submit" disabled={action.busy}>Log in</button>
	</form>
	<a class="button" href="/api/v1/google/start" data-sveltekit-reload>Log in with Google</a>
</Gate>
