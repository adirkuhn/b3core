import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { File as NodeFile } from 'node:buffer';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith, problem } from '#lib/testing.ts';
import Upload from './Upload.svelte';
import Page from './+page.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(async () => {
	invalidateAll.mockReset();
	// The FormData of jsdom cannot be sent by the fetch of Node: use Node's own.
	const empty = await new Response('', {
		headers: { 'content-type': 'application/x-www-form-urlencoded' }
	}).formData();
	vi.stubGlobal('FormData', empty.constructor);
});

/** Answers every request and keeps its type and body as text. */
function answer(status: number, body: unknown) {
	const sent: { type: string | null; body: string }[] = [];
	vi.stubGlobal('fetch', async (request: Request) => {
		sent.push({ type: request.headers.get('Content-Type'), body: await request.text() });
		return Response.json(body, { status });
	});
	return sent;
}

const xlsx = (name: string) => new NodeFile(['xlsx'], name) as unknown as File;

const imported: Schemas['PortfolioImport'] = {
	id: 'i1',
	uri: 'urn:b3lab:portfolio-import:i1',
	kind: 'trades',
	file_name: 'negociacao.xlsx',
	rows: 3,
	added: 2,
	skipped: 1,
	first_day: '2026-01-05',
	last_day: '2026-02-05',
	created_at: '2026-12-23T12:00:00Z'
};

function choose(file: File) {
	const input = screen.getByLabelText('Export of the investor area (.xlsx)');
	// jsdom cannot pick a file; bind:files also writes the list back.
	let files: unknown = [file];
	Object.defineProperty(input, 'files', {
		configurable: true,
		get: () => files,
		set: (value: unknown) => (files = value)
	});
	return fireEvent.change(input);
}

it('sends the file as multipart and lists the rows left out', async () => {
	const sent = answer(201, {
		import: imported,
		skipped_rows: [{ row: 4, reason: 'unhandled', detail: 'Leilão de Fração' }]
	});
	render(Upload);
	await choose(xlsx('negociacao.xlsx'));
	await fireEvent.click(screen.getByRole('button', { name: 'Import the file' }));
	expect(await screen.findByText(/2 new movements from 3 rows of the Negociação file/)).toBeTruthy();
	expect(screen.getByText('Row 4: not applied: Leilão de Fração')).toBeTruthy();
	expect(sent[0]?.type).toMatch(/^multipart\/form-data; boundary=/);
	expect(sent[0]?.body).toMatch(/name="file"; filename="negociacao.xlsx"/);
	expect(invalidateAll).toHaveBeenCalled();
});

it('explains a file that is not an export', async () => {
	answer(400, problem(400, 'UNKNOWN_FILE', [{ field: 'file', code: 'UNKNOWN_FILE' }]));
	render(Upload);
	await choose(xlsx('other.xlsx'));
	await fireEvent.click(screen.getByRole('button', { name: 'Import the file' }));
	expect((await screen.findByRole('alert')).textContent).toMatch(/not a Negociação or Movimentação export/);
});

const holding = (h: Partial<Schemas['Holding']>): Schemas['Holding'] => ({
	ticker: 'ABCD4',
	quantity: 0,
	cost: 0,
	average_price: 0,
	realised_profit: 0,
	income: 0,
	incomplete: false,
	...h
});

it('shows the held and sold holdings apart, the close as delayed, and deletes an import', async () => {
	render(Page, {
		data: {
			user: undefined as never,
			portfolio: {
				holdings: [
					holding({
						ticker: 'ABCD4',
						quantity: 100,
						cost: 1000,
						average_price: 10,
						first_buy: '2026-01-05',
						last_price: 12,
						last_day: '2026-12-22',
						market_value: 1200,
						open_profit: 200
					}),
					holding({ ticker: 'WXYZ3', realised_profit: -50, incomplete: true })
				]
			},
			imports: { items: [imported] }
		}
	} as never);
	expect(screen.getByRole('region', { name: 'Held' }).textContent).toMatch(/ABCD4/);
	expect(screen.getByRole('region', { name: 'Sold out' }).textContent).toMatch(/WXYZ3/);
	expect(screen.getByText(/delayed, Dec 22, 2026/)).toBeTruthy();
	expect(screen.getByText(/More sold than bought/)).toBeTruthy();

	const sent = answerWith(204);
	await fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
	await waitFor(() =>
		expect(sent[0]).toMatchObject({ method: 'DELETE', path: '/api/v1/portfolio/imports/i1' })
	);
	expect(await screen.findByText('Import deleted.')).toBeTruthy();
});
