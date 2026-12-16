<script lang="ts">
	// Pemotong foto profil: geser, zoom (roda, cubit, bilah, tombol), putar. Yang terlihat di kanvas = yang disimpan.
	import { t } from '#lib/i18n/index.svelte.ts';
	import { MAX_ZOOM, centered, clampView, scaleOf, zoomAt, type View } from '#lib/crop.ts';

	const SIZE = 384; // piksel hasil; batas server 512
	let { onsave }: { onsave: (jpegBase64: string) => Promise<boolean> } = $props();

	let dlg = $state<HTMLDialogElement>(), cv = $state<HTMLCanvasElement>();
	let src = $state.raw<HTMLCanvasElement | null>(null);
	let v = $state<View>({ x: 0, y: 0, zoom: 1 });
	let busy = $state(false);

	function canvas(w: number, h: number) {
		const c = document.createElement('canvas');
		c.width = w; c.height = h;
		return c;
	}
	/** Melempar galat bila berkas bukan gambar yang bisa dibaca peramban. */
	export async function open(file: File) {
		const bmp = await createImageBitmap(file); // orientasi EXIF sudah diterapkan
		const k = Math.min(1, 2048 / Math.max(bmp.width, bmp.height)); // foto kamera besar diperkecil agar geser tetap mulus
		const c = canvas(Math.max(1, Math.round(bmp.width * k)), Math.max(1, Math.round(bmp.height * k)));
		c.getContext('2d')!.drawImage(bmp, 0, 0, c.width, c.height);
		bmp.close();
		show(c);
		dlg!.showModal();
	}
	function show(c: HTMLCanvasElement) { src = c; v = centered(c.width, c.height, SIZE); }

	$effect(() => {
		if (!src || !cv) return;
		const g = cv.getContext('2d')!, s = scaleOf(v.zoom, src.width, src.height, SIZE);
		g.fillStyle = '#fff'; // PNG transparan: JPEG tidak punya alfa
		g.fillRect(0, 0, SIZE, SIZE);
		g.imageSmoothingQuality = 'high';
		g.drawImage(src, v.x, v.y, src.width * s, src.height * s);
	});

	const zoom = (z: number, px = SIZE / 2, py = SIZE / 2) => (v = zoomAt(v, z, px, py, src!.width, src!.height, SIZE));
	const pan = (dx: number, dy: number) => (v = clampView({ ...v, x: v.x + dx, y: v.y + dy }, src!.width, src!.height, SIZE));
	function rotate() {
		const c = canvas(src!.height, src!.width), g = c.getContext('2d')!;
		g.translate(c.width, 0);
		g.rotate(Math.PI / 2);
		g.drawImage(src!, 0, 0);
		show(c);
	}

	// Satu jari/mouse menggeser; dua jari menggeser sekaligus zoom (titik tengah dan jarak kedua jari).
	const touches = new Map<number, [number, number]>();
	const at = (e: MouseEvent): [number, number] => { const r = cv!.getBoundingClientRect(); return [((e.clientX - r.left) * SIZE) / r.width, ((e.clientY - r.top) * SIZE) / r.height]; };
	function grip() {
		const p = [...touches.values()], x = p.reduce((s, q) => s + q[0], 0) / p.length, y = p.reduce((s, q) => s + q[1], 0) / p.length;
		return { x, y, d: p.length > 1 ? Math.hypot(p[0][0] - p[1][0], p[0][1] - p[1][1]) : 0 };
	}
	function down(e: PointerEvent) { cv!.setPointerCapture(e.pointerId); touches.set(e.pointerId, at(e)); }
	function move(e: PointerEvent) {
		if (!touches.has(e.pointerId)) return;
		const a = grip();
		touches.set(e.pointerId, at(e));
		const b = grip();
		pan(b.x - a.x, b.y - a.y);
		if (a.d && b.d) zoom((v.zoom * b.d) / a.d, b.x, b.y);
	}
	const up = (e: PointerEvent) => touches.delete(e.pointerId);
	function wheel(e: WheelEvent) { e.preventDefault(); zoom(v.zoom * Math.exp(-e.deltaY * 0.0015), ...at(e)); }
	function key(e: KeyboardEvent) {
		const d = ({ ArrowLeft: [-12, 0], ArrowRight: [12, 0], ArrowUp: [0, -12], ArrowDown: [0, 12] } as Record<string, [number, number]>)[e.key];
		if (d) pan(...d);
		else if (e.key === '+' || e.key === '=') zoom(v.zoom * 1.15);
		else if (e.key === '-') zoom(v.zoom / 1.15);
		else return;
		e.preventDefault();
	}

	async function save() {
		busy = true;
		try { if (await onsave(cv!.toDataURL('image/jpeg', 0.88).split(',')[1])) dlg!.close(); } finally { busy = false; }
	}
	const tool = 'flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-slate-200 text-base text-slate-600 hover:bg-slate-100';
</script>

<dialog bind:this={dlg} aria-labelledby="crop-title" class="m-auto w-[min(94vw,26rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/50" onclose={() => { src = null; touches.clear(); }}>
	<div class="flex items-center justify-between border-b border-slate-200 px-5 py-3">
		<p id="crop-title" class="font-semibold">{t('prof.crop.title')}</p>
		<button type="button" class="flex h-8 w-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100" aria-label={t('common.cancel')} onclick={() => dlg?.close()}><i class="icon-x"></i></button>
	</div>
	<div class="p-5">
		<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
		<div role="application" aria-label={t('prof.crop.hint')} tabindex="0" onkeydown={key} class="relative aspect-square w-full overflow-hidden rounded-xl bg-slate-200 outline-none focus-visible:ring-2 focus-visible:ring-primary-500">
			<canvas bind:this={cv} width={SIZE} height={SIZE} class="h-full w-full cursor-grab touch-none active:cursor-grabbing" onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} onwheel={wheel}></canvas>
			<div class="pointer-events-none absolute inset-0 rounded-full border-2 border-[#fff] shadow-[0_0_0_999px_rgb(15_23_42/0.55)]"></div>
		</div>
		<p class="mt-3 text-center text-xs text-slate-500">{t('prof.crop.hint')}</p>
		<div class="mt-3 flex items-center gap-2">
			<button type="button" class={tool} title={t('prof.crop.out')} aria-label={t('prof.crop.out')} onclick={() => zoom(v.zoom / 1.25)}><i class="icon-zoom-out"></i></button>
			<input type="range" min="1" max={MAX_ZOOM} step="0.01" value={v.zoom} oninput={(e) => zoom(e.currentTarget.valueAsNumber)} aria-label={t('prof.crop.zoom')} class="min-w-0 flex-1 accent-primary-600" />
			<button type="button" class={tool} title={t('prof.crop.in')} aria-label={t('prof.crop.in')} onclick={() => zoom(v.zoom * 1.25)}><i class="icon-zoom-in"></i></button>
			<button type="button" class={tool} title={t('prof.crop.rotate')} aria-label={t('prof.crop.rotate')} onclick={rotate}><i class="icon-rotate-cw"></i></button>
		</div>
	</div>
	<div class="flex justify-end gap-2 border-t border-slate-200 px-5 py-3">
		<button type="button" class="rounded border px-4 py-2 text-sm hover:bg-slate-100" onclick={() => dlg?.close()}><i class="icon-x mr-1.5"></i>{t('common.cancel')}</button>
		<button type="button" disabled={busy} class="rounded bg-orange-600 px-4 py-2 text-sm text-white hover:bg-orange-700 disabled:opacity-50" onclick={save}><i class="icon-check mr-1.5"></i>{t('prof.crop.save')}</button>
	</div>
</dialog>
