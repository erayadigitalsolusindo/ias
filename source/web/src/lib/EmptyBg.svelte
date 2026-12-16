<script lang="ts">
	// Latar meja kerja: gradasi CSS tampil seketika, scene Three.js menyusul. Tanpa WebGL, gradasinya tetap dipakai.
	import { onMount } from 'svelte';
	import { theme } from '#lib/theme.svelte.ts';

	let { paused = false }: { paused?: boolean } = $props();
	let canvas: HTMLCanvasElement;
	let ready = $state(false);

	onMount(() => {
		let stop: (() => void) | undefined, gone = false;
		import('#lib/scene.ts')
			.then(({ createScene }) => {
				if (gone) return;
				stop = createScene(canvas, { dark: () => theme.dark, paused: () => paused });
				ready = true;
			})
			.catch((e) => console.warn('latar 3D tidak tersedia', e));
		return () => { gone = true; stop?.(); };
	});
</script>

<div class="bg pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
	<canvas bind:this={canvas} class="block h-full w-full transition-opacity duration-700 {ready ? '' : 'opacity-0'}"></canvas>
</div>

<style>
	.bg { background: linear-gradient(#4a92d0, #b4dcf5 45%, #fdf1d8 55%, #3a87c0 56%, #6cc9c6 68%, #eddcb3 74%); }
	:global(:root[data-theme='dark']) .bg { background: linear-gradient(#040a1c, #10264f 45%, #2a4470 55%, #0b2447 62%, #1b2130); }
</style>
