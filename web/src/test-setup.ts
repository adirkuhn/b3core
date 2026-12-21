// jsdom lays nothing out, so nothing ever resizes.
globalThis.ResizeObserver ??= class {
	observe() {}
	unobserve() {}
	disconnect() {}
};
