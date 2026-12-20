import { describeError } from './messages';

/** Runs changes one at a time and keeps the state that a form shows. */
export class Action {
	busy = $state(false);
	error = $state('');
	done = $state('');

	async run(work: () => Promise<unknown>, done = ''): Promise<void> {
		if (this.busy) return;
		this.busy = true;
		this.error = '';
		this.done = '';
		try {
			await work();
			this.done = done;
		} catch (e) {
			this.error = describeError(e);
		} finally {
			this.busy = false;
		}
	}
}
