<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, ApiError, call } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';

	let { job }: { job: string } = $props();
	let date = $state('');
	const action = new Action();

	function run(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			try {
				await call(
					api.POST('/api/v1/admin/jobs/{job}/runs', { params: { path: { job } }, body: date ? { date } : {} })
				);
			} catch (e) {
				// The only field is the day, so say what is wrong with it.
				if (e instanceof ApiError && e.code === 'VALIDATION_FAILED')
					throw new ApiError(400, 'INVALID_JOB_DATE');
				throw e;
			}
			await invalidateAll();
		}, 'The run is queued');
	}
</script>

<form class="row" onsubmit={run}>
	<div class="field">
		<label for="{job}-day">Day</label>
		<input id="{job}-day" type="date" bind:value={date} />
	</div>
	<button type="submit" disabled={action.busy}>Run</button>
</form>
<Notice error={action.error} done={action.done} />
