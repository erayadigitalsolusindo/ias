<script lang="ts">
	import { LOCAL_LOGIN } from '#lib/hrLogin.ts';
	import '../app.css';
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { QueryClient, QueryClientProvider } from '@tanstack/svelte-query';
	import { i18n, locales, localeNames, setLocale, t, te } from '#lib/i18n/index.svelte.ts';
	import type { Key } from '#lib/i18n/index.svelte.ts';
	import { auth, errKey, initAuth, loadMe, loadSso, logout, hrCompanies, portalUrl } from '#lib/auth.svelte.ts';
	import { co, leaveSupport, loadCompanies, resetCompanies, switchCompany, type SupportNotice } from '#lib/company.svelte.ts';
	import { appName, applyCachedBrand, brand, loadBrand } from '#lib/brand.svelte.ts';
	import { applyViewCurrency, loadViewRate, view, viewActive, viewFailed, viewNote } from '#lib/viewCurrency.svelte.ts';
	import { initTheme, theme, toggleTheme } from '#lib/theme.svelte.ts';
	import { api, getToken, setToken } from '#lib/api.ts';
	import { menu } from '#lib/menu.ts';
	import EmptyBg from '#lib/EmptyBg.svelte';
	import SelectSearch from '#lib/SelectSearch.svelte';
	import DatePicker from '#lib/DatePicker.svelte';
	import { startEnhance } from '#lib/enhance.ts';
	import Alerts from '#lib/Alerts.svelte';
	import Avatar from '#lib/Avatar.svelte';
	import LockScreen from '#lib/LockScreen.svelte';
	import { ask, notify } from '#lib/alerts.svelte.ts';
	import { idleLeft, mmss, resetIdle, touchIdle } from '#lib/idle.ts';
	import { enterFull } from '#lib/fullscreen.ts';
	import { restoreWins, type Mode, type Win } from '#lib/wins.ts';
	import { can, loadPerms, perms, resetPerms } from '#lib/permissions.svelte.ts';

	let { children } = $props();
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	const publicPaths = ['/login', '/register', '/verify-email', '/forgot-password', '/reset-password', '/docs'];

	// ---- Jendela: tiap menu dibuka sebagai jendela (iframe halaman yang sama) + tab di bawah ----
	const embedded = window.self !== window.top;
	const branded = applyCachedBrand();
	(window as any).__siakToken = getToken;
	if (!embedded) (window as any).__siakMe = loadMe; // dipanggil jendela profil setelah nama/foto berubah
	// Jendela tersemat diingat di peramban ini (hanya alamatnya) dan dibuka lagi saat halaman dimuat ulang.
	const winItems = [...menu.flatMap((g) => g.items), { href: '/account/profile', icon: 'circle-user', label: 'nav.profile' as Key }, { href: '/account/security', icon: 'shield-check', label: 'nav.security' as Key }];
	const pinned: string[] = (() => { try { const v = JSON.parse(localStorage.getItem('pinnedWins') ?? '[]'); return Array.isArray(v) ? v : []; } catch { return []; } })();
	// Muat ulang di tab peramban yang sama: semua jendela, tata letak, dan halaman di dalamnya kembali seperti semula.
	const saved = embedded ? null : restoreWins(sessionStorage.getItem('wins'), winItems);
	function saveWins() {
		if (embedded || !shell || !perms.ready) return;
		const list = wins.map((w) => {
			let src = w.src;
			try {
				const l = document.querySelector<HTMLIFrameElement>(`iframe[data-win="${w.id}"]`)!.contentWindow!.location;
				if (l.pathname.startsWith('/') && !publicPaths.includes(l.pathname)) src = l.pathname + l.search;
			} catch { /* jendela sedang di situs lain (SSO): pakai alamat terakhir */ }
			return { ...w, src };
		});
		sessionStorage.setItem('wins', JSON.stringify({ cid: co.active, activeId, mode, wins: list }));
	}
	let wins = $state<Win[]>(saved?.wins ?? winItems.filter((i) => i.href === '/' || pinned.includes(i.href)).filter((i, n, all) => all.findIndex((x) => x.href === i.href) === n)
		.map((i, id) => ({ id, href: i.href, label: i.label, icon: i.icon, min: false, max: true, pin: pinned.includes(i.href), x: 0.015 * (id % 4), y: 0.035 * (id % 4), z: i.href === '/' ? 1 : 0 })));
	$effect(() => { if (!embedded) localStorage.setItem('pinnedWins', JSON.stringify(wins.filter((w) => w.pin).map((w) => w.href))); });
	const tabs = $derived([...wins].sort((a, b) => +b.pin - +a.pin));
	let activeId = $state(saved?.activeId ?? 0);
	let mode = $state<Mode>(saved?.mode ?? 'free');
	let layoutOpen = $state(false);
	let menuOpen = $state(false);
	let meOpen = $state(false); // panel akun di header
	let q = $state('');
	let searchEl = $state<HTMLInputElement>();
	$effect(() => { if (menuOpen) searchEl?.focus(); else q = ''; });
	$effect(() => { if (menuOpen) loadCompanies().catch(() => {}); }); // nama/kode bisa baru diubah di jendela (iframe)
	let cat = $state<Key | ''>('');
	let langEl = $state<HTMLDialogElement>();
	// Menu yang boleh dilihat; pencarian mencakup judul dan keterangan di semua kelompok.
	const allowed = $derived(menu.map((g) => ({ ...g, items: g.items.filter((i) => (i.operator ? (i.operator === 'any' ? !!perms.level : perms.operator) : i.owner ? perms.role === 'owner' : !i.module || can(i.module))) })).filter((g) => g.items.length));
	const shown = $derived.by(() => {
		const s = q.trim().toLowerCase();
		if (!s) return allowed.filter((g) => !cat || g.label === cat);
		return allowed.map((g) => ({ ...g, items: g.items.filter((i) => `${t(i.label)} ${t(`d.${i.label}` as Key)}`.toLowerCase().includes(s)) })).filter((g) => g.items.length);
	});
	let seq = Math.max(winItems.length, ...(saved?.wins ?? []).map((w) => w.id));
	const modes: { k: Mode; n: number; cells: string[] }[] = [
		{ k: 'free', n: 1, cells: ['inset-0'] },
		{ k: 'one', n: 1, cells: ['inset-0'] },
		{ k: 'two', n: 2, cells: ['left-0 top-0 h-full w-1/2', 'right-0 top-0 h-full w-1/2'] },
		{ k: 'oneTwo', n: 3, cells: ['left-0 top-0 h-full w-1/2', 'right-0 top-0 h-1/2 w-1/2', 'right-0 bottom-0 h-1/2 w-1/2'] },
		{ k: 'four', n: 4, cells: ['left-0 top-0 h-1/2 w-1/2', 'right-0 top-0 h-1/2 w-1/2', 'left-0 bottom-0 h-1/2 w-1/2', 'right-0 bottom-0 h-1/2 w-1/2'] }
	];
	let top = Math.max(1, ...(saved?.wins ?? []).map((w) => w.z));
	function focusWin(w: Win) { w.min = false; activeId = w.id; if (w.z !== top) w.z = ++top; }
	const focusFront = () => { const w = wins.filter((x) => !x.min).sort((a, b) => b.z - a.z)[0]; if (w) focusWin(w); else activeId = -1; };
	function openWin(href: string, label: Key, icon: string) {
		if (href === '/company/new' && hrCompanies()) { location.href = hrCompanies(true); return; } // perusahaan ditambah di HR
		menuOpen = meOpen = false;
		const w = wins.find((x) => x.href === href);
		if (w) return focusWin(w);
		const n = wins.length % 4; // bertingkat, supaya jendela di belakangnya tetap kelihatan
		wins.push({ id: ++seq, href, label, icon, min: false, max: true, pin: false, x: 0.015 * n, y: 0.035 * n, z: 0 });
		focusWin(wins[wins.length - 1]);
	}
	function closeWin(id: number) {
		wins = wins.filter((w) => w.id !== id);
		if (activeId === id) focusFront();
	}
	$effect(() => { if (activeId >= 0) tick().then(() => document.querySelector('.tabs [data-on]')?.scrollIntoView({ inline: 'nearest', block: 'nearest' })); });
	// Klik kanan pada tab: tutup beberapa sekaligus. Tab tersemat tidak ikut tertutup.
	let tabMenu = $state<{ id: number; x: number; y: number } | null>(null);
	const tabActions = $derived.by(() => {
		const at = tabs.findIndex((w) => w.id === tabMenu?.id), me = tabs[at];
		if (!me) return [];
		const free = (l: Win[]) => l.filter((w) => !w.pin);
		return [
			{ key: 'tab.close' as Key, icon: 'x', list: [me] },
			{ key: 'tab.others' as Key, icon: 'copy-x', list: free(tabs.filter((w) => w !== me)) },
			{ key: 'tab.right' as Key, icon: 'arrow-right-to-line', list: free(tabs.slice(at + 1)) },
			{ key: 'tab.left' as Key, icon: 'arrow-left-to-line', list: free(tabs.slice(0, at)) },
			{ key: 'tab.all' as Key, icon: 'trash-2', list: free(tabs) }
		];
	});
	function openTabMenu(e: MouseEvent, w: Win) {
		e.preventDefault();
		const r = (e.currentTarget as Element).getBoundingClientRect();
		tabMenu = { id: w.id, x: Math.min(e.clientX || r.left, innerWidth - 270), y: innerHeight - (e.clientY || r.top) + 6 };
	}
	function closeTabs(list: Win[]) {
		const ids = new Set(list.map((w) => w.id));
		wins = wins.filter((w) => !ids.has(w.id));
		if (ids.has(activeId)) focusFront();
		tabMenu = null;
	}
	// Geser jendela lewat bilah judul (mode bebas). x/y = pecahan ukuran meja, jadi posisinya ikut saat layar berubah.
	function drag(e: PointerEvent, w: Win) {
		if (mode !== 'free' || w.max || e.button !== 0 || (e.target as Element).closest('button')) return;
		const bar = e.currentTarget as HTMLElement, win = bar.parentElement!.getBoundingClientRect(), desk = bar.parentElement!.parentElement!.getBoundingClientRect();
		const sx = e.clientX, sy = e.clientY, ox = w.x, oy = w.y;
		const clamp = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi);
		const move = (m: PointerEvent) => {
			// Bilah judul selalu tersisa di layar supaya jendela bisa ditarik kembali.
			w.x = ox + clamp(m.clientX - sx, desk.left - win.right + 140, desk.right - win.left - 140) / desk.width;
			w.y = oy + clamp(m.clientY - sy, desk.top - win.top, desk.bottom - win.top - bar.offsetHeight) / desk.height;
		};
		bar.setPointerCapture(e.pointerId); // tanpa ini iframe menelan gerakan pointer
		bar.addEventListener('pointermove', move);
		bar.addEventListener('lostpointercapture', () => bar.removeEventListener('pointermove', move), { once: true });
	}
	// Mode tata letak: jendela aktif lebih dulu, lalu urutan buka, sebanyak sel yang tersedia.
	const slots = $derived.by(() => {
		const m = modes.find((x) => x.k === mode)!;
		const vis = wins.filter((w) => !w.min).sort((a, b) => +(b.id === activeId) - +(a.id === activeId)).slice(0, m.n);
		return new Map(wins.filter((w) => vis.includes(w)).map((w, i) => [w.id, m.cells[i]]));
	});

	let now = $state(new Date());
	let full = $state(false);
	let leaving = false; // keluar lewat konfirmasi, jadi tidak perlu diberi tahu lagi
	const offerFull = () => notify('info', t('fs.off'), { label: t('fs.enter'), run: enterFull }, 8000);
	async function exitFull() {
		if (!(await ask(t('fs.ask'))) || !document.fullscreenElement) return;
		leaving = true;
		document.exitFullscreen();
	}
	const toggleFull = () => (document.fullscreenElement ? exitFull() : enterFull());
	// Esc menutup lapisan teratas dulu; bila tidak ada, baru menawarkan keluar dari layar penuh. Jendela (iframe) meneruskannya ke induk.
	function onEsc(e: KeyboardEvent) {
		if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('dialog[open], :popover-open')) return;
		if (embedded) (window.parent as any).__siakEsc?.();
		else if (tabMenu) tabMenu = null;
		else if (layoutOpen) layoutOpen = false;
		else if (meOpen) meOpen = false;
		else if (menuOpen) menuOpen = false;
		else if (document.fullscreenElement) exitFull();
	}
	if (!embedded) (window as any).__siakEsc = () => document.fullscreenElement && exitFull();
	// Kunci layar Ctrl+Alt+L. Disimpan di localStorage supaya muat ulang atau tab lain tetap terkunci; jendela (iframe) meneruskan ke induk.
	// Isinya alasan terkunci: '1' = dikunci sendiri, 'idle' = sesi habis karena tidak ada aktivitas.
	let locked = $state(embedded ? '' : (localStorage.getItem('locked') ?? ''));
	// Fokus pindah ke jendela (iframe) atau aplikasi lain: latar 3D berhenti. Iframe satu origin berbagi thread dengan induk, jadi animasi latar membuat ketikan tersendat.
	let away = $state(false);
	function lockScreen() {
		if (!shell) return;
		if (!auth.account?.has_pin) return notify('warning', t('lock.noPin'), { label: t('lock.setPin'), run: () => openWin('/account/profile', 'nav.profile', 'circle-user') }, 8000);
		lock('1');
	}
	function lock(why: '1' | 'idle') {
		menuOpen = layoutOpen = meOpen = false; tabMenu = null;
		document.querySelectorAll<HTMLDialogElement>('dialog[open]').forEach((d) => d.close()); // dialog modal akan menutupi dan mematikan isian PIN
		locked = why; localStorage.setItem('locked', why);
	}
	const unlock = () => { resetIdle(); locked = ''; localStorage.removeItem('locked'); };
	// Sesi habis karena tidak ada aktivitas. Tanpa PIN layar tidak bisa dibuka lagi, jadi pilihan kunci layar pun berakhir keluar.
	let left = $state(idleLeft());
	let ending = false;
	async function idleTick() {
		if (!auth.account || isPublic || ending) return;
		left = idleLeft();
		if (left) return;
		if (auth.account.idle_action !== 'logout' && auth.account.has_pin) { if (!locked) lock('idle'); return; }
		ending = true;
		await out();
		ending = false;
		notify('warning', t('idle.ended'), undefined, 60000);
	}
	function onLockKey(e: KeyboardEvent) {
		if (!e.ctrlKey || !e.altKey || e.code !== 'KeyL') return;
		e.preventDefault();
		if (embedded) (window.parent as any).__siakLock?.(); else lockScreen();
	}
	if (!embedded) (window as any).__siakLock = lockScreen;
	const hhmm = $derived(now.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }).replace('.', ':'));
	const tgl = $derived(now.toLocaleDateString(i18n.locale === 'en' ? 'en-GB' : i18n.locale, { day: 'numeric', month: 'short', year: 'numeric' }));

	onMount(() => {
		initTheme();
		// Jendela (iframe) dan induk satu origin: bahasa/tema disinkronkan lewat event storage.
		const sync = (e: StorageEvent) => {
			if (e.key === 'theme') initTheme();
			if (e.key === 'brand') applyCachedBrand();
			if (e.key === 'viewCurrency') applyViewCurrency(e.newValue);
			if (e.key === 'locked' && !embedded) locked = e.newValue ?? '';
			if (e.key === 'loggedOut' && !embedded && auth.account) location.href = LOCAL_LOGIN; // keluar di tab lain; logout HR-nya mungkin belum selesai
			if (e.key === 'locale' && (locales as readonly string[]).includes(e.newValue ?? '')) { i18n.locale = e.newValue as typeof i18n.locale; document.documentElement.lang = i18n.locale; }
		};
		window.addEventListener('storage', sync);
		const clock = setInterval(() => (now = new Date()), 15000);
		const idle = embedded ? 0 : setInterval(idleTick, 1000);
		const acts = ['pointermove', 'pointerdown', 'keydown', 'wheel'] as const;
		const act = () => { if (auth.account) touchIdle(); };
		for (const a of acts) window.addEventListener(a, act, { capture: true, passive: true });
		const fs = () => {
			full = !!document.fullscreenElement;
			if (!full && !leaving && auth.account) offerFull();
			leaving = false;
		};
		const off = () => notify('danger', t('alert.offline'), undefined, 9000), on = () => notify('success', t('alert.online'));
		document.addEventListener('keydown', onEsc);
		document.addEventListener('keydown', onLockKey);
		if (!embedded) { window.addEventListener('offline', off); window.addEventListener('online', on); }
		document.addEventListener('fullscreenchange', fs);
		return () => { window.removeEventListener('storage', sync); clearInterval(clock); clearInterval(idle); for (const a of acts) window.removeEventListener(a, act, { capture: true }); document.removeEventListener('fullscreenchange', fs); document.removeEventListener('keydown', onEsc); document.removeEventListener('keydown', onLockKey); window.removeEventListener('offline', off); window.removeEventListener('online', on); };
	});
	onMount(() => {
		document.documentElement.lang = i18n.locale;
		const fresh = embedded ? undefined : loadBrand();
		if (!embedded) loadSso(); // alamat Portal di bilah atas
		(branded ? initAuth() : Promise.resolve(fresh).then(initAuth)).then(() => { if (!embedded) locked = localStorage.getItem('locked') ?? ''; }); // kunci milik akun lain sudah dibuang; kunjungan pertama: tunggu merek dulu supaya logo bawaan tidak sempat terlihat
		return startEnhance();
	});

	const isPublic = $derived(publicPaths.includes(page.url.pathname));
	const shell = $derived(!!auth.account && co.ready && co.list.length > 0 && !isPublic && page.url.pathname !== '/accept-invite');
	const covered = $derived(!!locked && !!auth.account && !isPublic);
	const title = $derived.by(() => {
		const w = shell ? wins.find((x) => x.id === activeId && !x.min) : undefined;
		return [w && t(w.label), brand.name].filter(Boolean).join(' · ') || appName(); // judul tab tidak boleh kosong: peramban menampilkan URL
	});
	// Masuk lewat SSO kembali tanpa aksi pengguna, jadi peramban menolak layar penuh otomatis: tawarkan sekali per sesi.
	$effect(() => {
		if (embedded || !shell || document.fullscreenElement || sessionStorage.getItem('fsHint')) return;
		sessionStorage.setItem('fsHint', '1');
		offerFull();
	});
	const active = (href: string) => {
		const [path, query] = href.split('?');
		if (path === '/') return page.url.pathname === '/';
		if (!page.url.pathname.startsWith(path)) return false;
		// pelanggan dan pemasok memakai satu rute; dibedakan lewat ?kind=
		return path !== '/master/partners' || (page.url.searchParams.get('kind') === 'supplier') === (query === 'kind=supplier');
	};

	$effect(() => {
		const path = page.url.pathname;
		if (!auth.ready) return;
		if (!auth.account) {
			// Undangan: simpan token, lanjutkan setelah login.
			if (path === '/accept-invite') sessionStorage.setItem('pendingInvite', page.url.searchParams.get('token') ?? '');
			if (!isPublic) goto('/login');
			return;
		}
		if (!co.ready) {
			// Alamat langsung /company/new: dibuka sebagai tab, kecuali untuk perusahaan pertama (belum ada meja kerja).
			loadCompanies().then(() => { if (!embedded && co.list.length && path === '/company/new') { openWin(path, 'win.addCompany', 'circle-plus'); goto('/'); } });
			return;
		}
		const pending = sessionStorage.getItem('pendingInvite');
		if (pending && path !== '/accept-invite') goto(`/accept-invite?token=${encodeURIComponent(pending)}`);
		else if (!co.list.length && path !== '/company/new' && path !== '/accept-invite' && !isPublic) goto('/company/new');
	});
	// Izin dimuat ulang tiap perusahaan aktif berganti.
	// Bergantung pada id akun (bukan objeknya): loadMe() mengganti objek dan memicu muat ulang izin -> halaman remount -> loop.
	const accountId = $derived(auth.account?.id);
	$effect(() => {
		if (accountId && co.active) { perms.ready = false; loadPerms().catch(() => resetPerms()); }
	});
	// Kurs mata uang tampilan: diambil saat dipilih, lalu disegarkan tiap 5 menit.
	$effect(() => {
		if (!accountId || view.code === 'IDR') return;
		loadViewRate();
		const every = setInterval(loadViewRate, 300_000);
		return () => clearInterval(every);
	});
	async function change(e: Event) {
		const el = e.target as HTMLSelectElement;
		try { await switchCompany(el.value); } catch (x) { el.value = co.active; notify('danger', te(errKey(x))); return; }
		entered();
	}
	function entered() {
		client.clear();
		notify('success', `${t('alert.switched')}: ${co.list.find((c) => c.id === co.active)?.name ?? ''}`);
		goto('/');
	}
	// Akses dukungan: semua anggota melihat siapa yang masuk dan alasannya; dicek tiap menit.
	let support = $state<SupportNotice | null>(null);
	let supportSeen = $state(0); // id terakhir yang sudah ditutup, per perusahaan
	const supporting = $derived(!!support?.active && support.email === auth.account?.email);
	$effect(() => {
		if (embedded || !accountId || !co.active) return;
		const cid = co.active;
		support = null;
		supportSeen = Number(localStorage.getItem(`supportSeen:${cid}`) ?? 0);
		const load = () => api<{ notice: SupportNotice | null }>('/api/company/support').then((r) => { if (cid === co.active) support = r.notice; }).catch(() => {});
		load();
		const timer = setInterval(load, 60_000);
		return () => clearInterval(timer);
	});
	$effect(() => {
		if (!supporting) return;
		const timer = setTimeout(endSupport, Math.max(0, new Date(support!.until).getTime() - Date.now()));
		return () => clearTimeout(timer);
	});
	async function endSupport() {
		try { await leaveSupport(); } catch (x) { notify('danger', te(errKey(x))); return; }
		entered();
	}
	const time = (s: string) => new Date(s).toLocaleString(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' });
	// Dipanggil jendela Tambah Perusahaan dan panel Operator: token baru harus dipakai induk juga, lalu semua jendela dimuat ulang.
	if (!embedded) (window as any).__siakCreated = async (token: string) => {
		setToken(token);
		await loadCompanies();
		const w = wins.find((x) => x.href === '/company/new');
		if (w) closeWin(w.id);
		entered();
	};
	async function out() {
		await logout();
		client.clear();
		resetCompanies();
		resetPerms();
		sessionStorage.removeItem('wins');
		goto('/login');
	}
	const flags = { id: 'id', en: 'gb', ja: 'jp', ko: 'kr', zh: 'cn' };
</script>

<!-- Alamat tidak berubah saat pindah jendela, jadi judul tab mengikuti jendela aktif. Halaman login punya judul sendiri. -->
<svelte:window onpagehide={saveWins} onblur={() => (away = true)} onfocus={() => (away = false)} />
<svelte:head>{#if page.url.pathname !== '/login'}<title>{title}</title>{/if}{#if brand.favicon}<link rel="icon" href={brand.favicon} />{/if}</svelte:head>

{#snippet langSwitch()}
	<button class="flex h-10 w-10 items-center justify-center rounded-full bg-primary-100 text-lg text-primary-900 hover:opacity-80" title={t('lang.title')} onclick={() => langEl?.showModal()}><i class="icon-languages"></i></button>
{/snippet}

{#snippet tab(w: Win)}
	{@const on = w.id === activeId && !w.min}
	<div role="group" data-on={on || undefined} class="flex shrink-0 items-center rounded-lg border {on ? 'border-primary-200 bg-primary-100 font-semibold text-primary-900' : 'border-slate-200 bg-white text-slate-600 hover:bg-primary-50'}" oncontextmenu={(e) => openTabMenu(e, w)}>
		<button class="flex max-w-48 items-center gap-2 py-1.5 pl-1.5 pr-3 text-sm" onclick={() => focusWin(w)}>
			<span class="flex h-6 w-6 items-center justify-center rounded-md bg-primary-800 text-sm text-white"><i class="icon-{w.icon}"></i></span><span class="truncate">{t(w.label)}</span>
		</button>
		{#if w.pin}<button class="pr-2.5 text-primary-900" title={t('win.unpin')} onclick={() => (w.pin = false)}><i class="icon-pin"></i></button>{:else}<button class="pr-2.5 text-slate-400 hover:text-slate-800" title={t('win.close')} onclick={() => closeWin(w.id)}><i class="icon-x"></i></button>{/if}
	</div>
{/snippet}

{#snippet viewBar()}
	{#if viewActive()}<p class="bg-amber-100 px-4 py-1.5 text-xs text-amber-900" role="status">{viewNote()}. {t('cur.note')}</p>
	{:else if viewFailed()}<p class="bg-red-50 px-4 py-1.5 text-xs text-red-600" role="alert">{view.code}: {t('cur.failed')}</p>{/if}
{/snippet}

{#snippet themeBtn()}
	<button class="flex h-10 w-10 items-center justify-center rounded-full text-lg {theme.dark ? 'bg-indigo-100 text-indigo-600' : 'bg-amber-100 text-amber-600'} hover:opacity-80" title={t(theme.dark ? 'ui.light' : 'ui.dark')} onclick={toggleTheme}><i class="{theme.dark ? 'icon-moon' : 'icon-sun'}"></i></button>
{/snippet}

<QueryClientProvider {client}>
	<div class="min-h-screen bg-slate-50 text-slate-800">
		{#if embedded}
			<main>{#if auth.ready && (isPublic || (auth.account && co.ready)) && perms.ready}{@render viewBar()}{@render children()}{:else}<p class="p-8">{t('common.loading')}</p>{/if}</main>
		{:else if shell}
			<div class="flex h-screen flex-col bg-primary-50" inert={covered}>
				<header class="relative z-30 flex items-center gap-2 border-b border-slate-200 bg-white px-3 py-1.5 lg:gap-4 lg:px-4">
					<a href="/" aria-label={appName()} class="flex shrink-0 items-center gap-2"><img src={brand.logo || '/logo.webp'} alt={brand.name ? '' : appName()} class="logo h-10 w-auto max-w-20 object-contain lg:max-w-40" />{#if brand.name}<span class="hidden max-w-36 truncate text-[17px] font-bold text-primary-900 lg:inline xl:max-w-60">{brand.name}</span>{/if}</a>
					<div class="flex min-w-0 max-w-sm flex-1 items-center gap-2 lg:max-w-none lg:flex-initial lg:rounded-xl lg:border lg:border-slate-200 lg:bg-slate-50 lg:py-1 lg:pl-2 lg:pr-1.5">
						<span class="hidden h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary-800 text-base text-white lg:flex"><i class="icon-building-2"></i></span>
						<select class="h-10 w-full min-w-0 truncate lg:h-8 lg:w-48 border border-slate-200 pl-2 text-sm font-semibold text-slate-800" aria-label={t('win.company')} value={co.active} onchange={change}>
							{#each co.list as c}<option class="bg-white" value={c.id}>{c.code ? `[${c.code}] ` : ''}{c.name}</option>{/each}
						</select>
						<button type="button" onclick={() => openWin('/company/new', 'win.addCompany', 'circle-plus')} class="hidden h-8 shrink-0 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 text-sm font-medium text-primary-900 hover:bg-primary-50 lg:flex"><i class="icon-plus"></i><span class="hidden xl:inline">{t('win.addCompany')}</span></button>
					</div>
					<div class="ml-auto flex shrink-0 items-center gap-2 text-sm">
						<div class="hidden lg:block">{@render themeBtn()}</div>
						<div class="flex items-center gap-2 lg:gap-1 lg:rounded-full lg:border lg:border-slate-200 lg:bg-slate-50 lg:p-1 lg:shadow-sm">
							<button class="flex h-10 w-10 items-center justify-center rounded-full text-lg {menuOpen ? 'bg-primary-800 text-white' : 'bg-primary-100 text-primary-900'} hover:opacity-80" title={t('win.menu')} onclick={() => (menuOpen = !menuOpen)}><i class="icon-{menuOpen ? 'x' : 'layout-grid'}"></i></button>
							{#if portalUrl()}<a href={portalUrl()} class="hidden h-10 w-10 items-center justify-center rounded-full bg-primary-100 text-lg text-primary-900 hover:opacity-80 lg:flex" title={t('nav.portal')} aria-label={t('nav.portal')}><i class="icon-app-window"></i></a>{/if}
							<div class="hidden lg:block">{@render langSwitch()}</div>
							<button class="hidden h-10 w-10 items-center justify-center rounded-full bg-slate-100 text-lg text-slate-600 hover:opacity-80 lg:flex" title={t('fs.enter')} onclick={toggleFull}><i class="{full ? 'icon-minimize' : 'icon-maximize'}"></i></button>
						</div>
						{#if meOpen}<div class="fixed inset-0" aria-hidden="true" onpointerdown={() => (meOpen = false)}></div>{/if}
						<details class="relative" bind:open={meOpen}>
							<summary aria-label={auth.account?.name} class="flex cursor-pointer list-none items-center gap-2 rounded-full hover:opacity-90 lg:bg-slate-100 lg:py-1 lg:pl-1 lg:pr-3">
								<Avatar class="h-10 w-10 text-sm" />
								<span class="hidden max-w-48 text-left leading-tight lg:block"><span class="block truncate text-sm font-semibold">{auth.account?.name}</span><span class="block truncate text-xs capitalize text-slate-500">{te(`role.${perms.role}`)}</span></span>
								<i class="icon-chevron-down hidden text-slate-500 lg:inline"></i>
							</summary>
							<div class="absolute right-0 z-50 mt-2 max-h-[calc(100dvh-5rem)] w-60 overflow-y-auto rounded-xl border border-slate-200 bg-white p-1 shadow-xl lg:w-52">
								<!-- Layar sempit: header satu baris, tombol yang jarang dipakai pindah ke sini. -->
								<div class="mb-1 border-b border-slate-200 pb-1 lg:hidden">
									<div class="px-3 py-2 leading-tight"><span class="block truncate text-sm font-semibold">{auth.account?.name}</span><span class="block truncate text-xs capitalize text-slate-500">{te(`role.${perms.role}`)}</span></div>
									<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => openWin('/company/new', 'win.addCompany', 'circle-plus')}><i class="icon-plus text-base text-primary-900"></i>{t('win.addCompany')}</button>
									{#if portalUrl()}<a href={portalUrl()} class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50"><i class="icon-app-window text-base text-primary-900"></i>{t('nav.portal')}</a>{/if}
									<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { meOpen = false; langEl?.showModal(); }}><i class="icon-languages text-base text-primary-900"></i>{t('lang.title')}</button>
									<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { meOpen = false; toggleTheme(); }}><i class="{theme.dark ? 'icon-sun' : 'icon-moon'} text-base text-primary-900"></i>{t(theme.dark ? 'ui.light' : 'ui.dark')}</button>
									<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { meOpen = false; toggleFull(); }}><i class="{full ? 'icon-minimize' : 'icon-maximize'} text-base text-primary-900"></i>{t('fs.enter')}</button>
								</div>
								<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => openWin('/account/profile', 'nav.profile', 'circle-user')}><i class="icon-circle-user text-base text-primary-900"></i>{t('nav.profile')}</button>
								<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => openWin('/account/security', 'nav.security', 'shield-check')}><i class="icon-shield-check text-base text-primary-900"></i>{t('nav.security')}</button>
								<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { meOpen = false; lockScreen(); }}><i class="icon-lock text-base text-primary-900"></i><span class="flex-1">{t('lock.now')}</span><kbd class="text-[10px] text-slate-400">{t('lock.shortcut')}</kbd></button>
								{#if brand.whatsapp}<a href="https://wa.me/{brand.whatsapp}" target="_blank" rel="noopener" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-primary-50"><i class="icon-message-circle text-base text-primary-900"></i>{t('sup.whatsapp')}</a>{/if}
								{#if brand.email}<a href="mailto:{brand.email}" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-primary-50"><i class="icon-mail text-base text-primary-900"></i>{t('sup.email')}</a>{/if}
								<button class="mt-1 flex w-full items-center gap-2.5 border-t border-slate-200 px-3 pb-1.5 pt-2.5 text-left text-red-600 hover:opacity-80" onclick={out}><i class="icon-log-out text-base"></i>{t('nav.logout')}</button>
							</div>
						</details>
					</div>
				</header>

				{#if support && (supporting || support.id > supportSeen)}
					<div role="status" class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-amber-300 bg-amber-100 px-4 py-2 text-sm text-amber-900">
						<i class="icon-shield-check"></i>
						<span class="min-w-0 flex-1">{#if supporting}{t('support.mine')} {time(support.until)}.{:else}<strong>{support.name || support.email}</strong> ({support.email}) {t(support.active ? 'support.active' : 'support.past')} {time(support.at)}.{/if} {t('support.reason')}: {support.reason}</span>
						{#if supporting}<button class="rounded border border-amber-700 px-2 py-1 font-medium" onclick={endSupport}>{t('support.leave')}</button>
						{:else}<button class="rounded border border-amber-700 px-2 py-1 font-medium" onclick={() => { supportSeen = support!.id; localStorage.setItem(`supportSeen:${co.active}`, String(supportSeen)); }}>{t('support.ok')}</button>{/if}
					</div>
				{/if}

				<div class="relative min-h-0 flex-1 overflow-hidden">
					<EmptyBg paused={away || covered || menuOpen || mode !== 'free' || wins.some((w) => w.id === activeId && w.max && !w.min)} />
					{#if !perms.ready}<p class="p-8">{t('common.loading')}</p>{:else}
						<div class="absolute inset-0 isolate [container-type:size]">
						{#each wins as w (w.id)}
							{@const tiled = mode !== 'free' && mode !== 'one'}
							{@const cell = tiled ? (slots.get(w.id) ?? '') : !w.min && (mode === 'free' || w.id === activeId) ? (mode === 'one' || w.max ? 'inset-0' : 'inset-3 md:inset-x-[8%] md:bottom-[12%] md:top-4 xl:inset-x-[15%]') : ''}
							<section role="group" aria-label={t(w.label)} class="absolute {cell ? 'flex' : 'hidden'} flex-col overflow-hidden border border-slate-200 bg-white {mode === 'free' && !w.max ? 'rounded-xl shadow-2xl' : ''} {cell}" style="z-index:{w.z};{mode === 'free' && !w.max ? `translate:${w.x * 100}cqw ${w.y * 100}cqh` : ''}" onpointerdown={() => focusWin(w)}>
								<!-- svelte-ignore a11y_no_static_element_interactions -->
								<div class="flex items-center gap-2 border-b border-slate-200 bg-white px-3 py-2 {mode === 'free' && !w.max ? 'cursor-move touch-none select-none' : ''}" onpointerdown={(e) => drag(e, w)} ondblclick={(e) => { if (mode === 'free' && !(e.target as Element).closest('button')) w.max = !w.max; }}>
									<span class="flex h-6 w-6 items-center justify-center rounded-md bg-primary-800 text-sm text-white"><i class="icon-{w.icon}"></i></span>
									<span class="flex-1 truncate text-sm font-semibold {w.id === activeId ? '' : 'opacity-50'}">{t(w.label)}</span>
									<button class="rounded px-1 {w.pin ? 'bg-primary-100 text-primary-800' : 'text-slate-500 hover:text-slate-900'}" title={t(w.pin ? 'win.unpin' : 'win.pin')} aria-pressed={w.pin} onclick={() => (w.pin = !w.pin)}><i class="icon-pin"></i></button>
									<button class="px-1 text-slate-500 hover:text-slate-900" title={t('win.reload')} onclick={(e) => e.currentTarget.closest('section')?.querySelector('iframe')?.contentWindow?.location.reload()}><i class="icon-refresh-cw"></i></button>
									<button class="px-1 text-slate-500 hover:text-slate-900" title={t('win.min')} onclick={() => { w.min = true; focusFront(); }}><i class="icon-minus"></i></button>
									{#if mode === 'free'}<button class="px-1 text-slate-500 hover:text-slate-900" title={t('win.max')} onclick={() => (w.max = !w.max)}><i class="{w.max ? 'icon-minimize-2' : 'icon-maximize-2'}"></i></button>{/if}
									<button class="px-1 text-slate-500 hover:text-slate-900" title={t('win.close')} onclick={() => closeWin(w.id)}><i class="icon-x"></i></button>
								</div>
								<iframe data-win={w.id} title={t(w.label)} src={(saved?.cid === co.active && w.src) || w.href} class="min-h-0 w-full flex-1 border-0 bg-slate-50"></iframe>
								<!-- Klik di dalam iframe tidak sampai ke induk; lapisan ini menangkap klik pertama untuk membawa jendela ke depan. -->
								{#if mode === 'free' && w.id !== activeId}<div class="absolute inset-x-0 bottom-0 top-10"></div>{/if}
							</section>
						{/each}
						</div>
					{/if}
					{#if menuOpen}
						<div class="absolute inset-0 z-20 flex flex-col bg-slate-50">
							<div class="flex flex-wrap items-center gap-3 border-b border-slate-200 bg-white px-4 py-3 md:px-6">
								<div class="relative min-w-56 flex-1">
									<i class="icon-search pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-slate-400"></i>
									<input bind:this={searchEl} bind:value={q} placeholder={t('win.search')} aria-label={t('win.search')} class="w-full rounded-xl border border-slate-200 bg-white py-3 pl-11 pr-4 text-sm outline-none focus:border-primary-500" />
								</div>
								<button class="flex h-10 w-10 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title={t('win.close')} onclick={() => (menuOpen = false)}><i class="icon-x"></i></button>
							</div>
							<div class="flex min-h-0 flex-1 flex-col md:flex-row">
								<nav class="flex shrink-0 gap-1 overflow-auto border-b border-slate-200 bg-white p-3 md:w-60 md:flex-col md:border-b-0 md:border-r" aria-label={t('win.menu')}>
									{#each [{ label: '' as const, icon: 'layout-grid', n: allowed.reduce((n, g) => n + g.items.length, 0) }, ...allowed.map((g) => ({ label: g.label, icon: g.icon, n: g.items.length }))] as g}
										{@const on = !q.trim() && cat === g.label}
										<button class="flex shrink-0 items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm font-medium {on ? 'bg-primary-100 text-primary-900' : 'text-slate-600 hover:bg-primary-50'}" aria-pressed={on} onclick={() => { cat = g.label; q = ''; }}>
											<i class="icon-{g.icon} text-lg"></i><span class="flex-1 whitespace-nowrap">{t(g.label || 'win.all')}</span><span class="text-xs tabular-nums text-slate-400">{g.n}</span>
										</button>
									{/each}
								</nav>
								<div class="min-h-0 flex-1 overflow-y-auto p-4 md:p-6">
									{#each shown as g (g.label)}
										<section class="mb-8">
											<h2 class="text-base font-bold text-primary-900">{t(g.label)}</h2>
											<p class="mb-3 text-sm text-slate-500">{t(`d.${g.label}` as Key)}</p>
											<div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
												{#each g.items as i (i.href)}
													<button class="group flex items-start gap-3 rounded-xl border border-slate-200 bg-white p-3.5 text-left transition hover:border-primary-400 hover:shadow-md" onclick={() => openWin(i.href, i.label, i.icon)}>
														<span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary-100 text-xl text-primary-900 transition group-hover:bg-primary-800 group-hover:text-white"><i class="icon-{i.icon}"></i></span>
														<span class="min-w-0 flex-1"><span class="block text-sm font-semibold text-slate-800">{t(i.label)}</span><span class="mt-0.5 block text-xs normal-case leading-snug text-slate-500">{t(`d.${i.label}` as Key)}</span></span>
														{#if wins.some((w) => w.href === i.href)}<span class="shrink-0 rounded-full bg-primary-100 px-2 py-0.5 text-[11px] font-medium text-primary-900">{t('win.opened')}</span>{/if}
													</button>
												{/each}
											</div>
										</section>
									{:else}<p class="py-16 text-center text-sm text-slate-500">{t('win.none')}</p>{/each}
								</div>
							</div>
						</div>
					{/if}
				</div>

				<footer class="relative z-30 flex items-center gap-2 border-t border-slate-200 bg-slate-50 px-4 py-2">
					<!-- Tab tersemat punya wadah sendiri, jadi diam saat tab lain digulir. -->
					{#if tabs.some((w) => w.pin)}<div class="flex max-w-[50%] shrink-0 items-center gap-1.5 overflow-x-auto border-r border-slate-200 pr-2">{#each tabs.filter((w) => w.pin) as w (w.id)}{@render tab(w)}{/each}</div>{/if}
					<div class="tabs flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto [scrollbar-width:none]" onwheel={(e) => (e.currentTarget.scrollLeft += e.deltaY)}>{#each tabs.filter((w) => !w.pin) as w (w.id)}{@render tab(w)}{/each}</div>
					<div class="relative">
						<button class="flex h-9 w-9 items-center justify-center rounded-lg border text-lg text-primary-900 hover:bg-primary-50 {layoutOpen ? 'border-primary-200 bg-primary-100' : 'border-slate-200 bg-white'}" title={t('win.layout')} aria-expanded={layoutOpen} onclick={() => (layoutOpen = !layoutOpen)}><i class="icon-panels-top-left"></i></button>
						{#if layoutOpen}
							<ul class="absolute bottom-full right-0 mb-3 w-60 rounded-xl border border-slate-200 bg-white p-2 shadow-2xl">
								{#each modes as m}
									<li><button class="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm font-medium text-slate-700 hover:bg-primary-50 {mode === m.k ? 'bg-primary-100 text-primary-900' : ''}" onclick={() => { mode = m.k; layoutOpen = false; }}>
										<span class="relative inline-block h-7 w-10 shrink-0 rounded border border-primary-200 bg-primary-50">
											{#each m.cells as c}<i class="absolute {m.k === 'free' ? 'inset-x-2 inset-y-1 rounded-[2px] border border-primary-300 bg-primary-100' : `rounded border-[1.5px] border-transparent bg-primary-300 bg-clip-padding ${c}`}"></i>{/each}
										</span>{t(`win.${m.k}`)}{#if mode === m.k}<i class="icon-check ml-auto text-base"></i>{/if}</button></li>
								{/each}
							</ul>
						{/if}
					</div>
					<div role="timer" class="flex h-9 shrink-0 items-center gap-1.5 rounded-lg border px-2.5 text-sm font-semibold tabular-nums {left <= 60 ? 'border-red-200 bg-red-100 text-red-700' : 'border-slate-200 bg-white text-slate-600'}" title={t('idle.left')} aria-label="{t('idle.left')}: {mmss(left)}"><i class="icon-timer" aria-hidden="true"></i>{mmss(left)}</div>
					<div class="px-2 text-right text-xs leading-tight text-slate-600"><div class="text-sm font-semibold text-slate-800">{hhmm}</div><div>{tgl}</div></div>
				</footer>
			</div>
		{:else}
			{#if page.url.pathname === '/login'}<div class="fixed right-4 top-4 z-20 flex items-center gap-2">{@render themeBtn()}{@render langSwitch()}</div>{:else}
			<header inert={covered} class="flex items-center justify-between border-b border-slate-200 bg-white px-6 py-3">
				<a href="/">{#if auth.ready}<img src={brand.logo || '/logo.webp'} alt={appName()} class="logo h-9 w-auto max-w-40 object-contain" />{/if}</a>
				<div class="flex items-center gap-3 text-sm">
					{#if auth.account}
						<a href="/account/profile" class="hover:underline">{t('nav.profile')}</a>
						<button class="hover:underline" onclick={out}>{t('nav.logout')}</button>
					{/if}
					{@render themeBtn()}{@render langSwitch()}
				</div>
			</header>
			{/if}
			<main inert={covered}>
				{#if auth.ready && (isPublic || (auth.account && co.ready))}{@render viewBar()}{@render children()}{:else}<p class="p-8">{t('common.loading')}</p>{/if}
			</main>
		{/if}
		{#if covered}<LockScreen idle={locked === 'idle'} onunlock={unlock} onlogout={out} />{/if}
		{#if tabMenu}
			{@const w = wins.find((x) => x.id === tabMenu!.id)}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div class="fixed inset-0 z-40" onpointerdown={() => (tabMenu = null)} oncontextmenu={(e) => { e.preventDefault(); tabMenu = null; }}></div>
			<div role="menu" class="fixed z-50 w-64 rounded-xl border border-slate-200 bg-white p-1.5 text-sm text-slate-700 shadow-2xl" style="left:{tabMenu.x}px;bottom:{tabMenu.y}px">
				{#if w}<button role="menuitem" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { w.pin = !w.pin; tabMenu = null; }}><i class="icon-{w.pin ? 'pin-off' : 'pin'} text-base"></i>{t(w.pin ? 'win.unpin' : 'win.pin')}</button>
					<div class="my-1 border-t border-slate-200"></div>{/if}
				{#each tabActions as a (a.key)}
					<button role="menuitem" disabled={!a.list.length} class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left enabled:hover:bg-primary-50 disabled:opacity-40 {a.key === 'tab.all' ? 'text-red-600' : ''}" onclick={() => closeTabs(a.list)}><i class="icon-{a.icon} text-base"></i>{t(a.key)}</button>
				{/each}
			</div>
		{/if}
		<SelectSearch /><DatePicker /><Alerts />
		<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
		<dialog bind:this={langEl} aria-labelledby="lang-title" class="m-auto w-[min(92vw,26rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclick={(e) => { if (e.target === langEl) langEl?.close(); }}>
			<div class="p-5">
				<div class="mb-4 flex items-center justify-between"><h2 id="lang-title" class="text-base font-bold">{t('lang.title')}</h2><button class="flex h-8 w-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100" title={t('win.close')} onclick={() => langEl?.close()}><i class="icon-x"></i></button></div>
				<div class="grid gap-2">
					{#each locales as l}
						<button class="flex items-center gap-3 rounded-xl border px-4 py-3 text-left text-sm font-medium {i18n.locale === l ? 'border-primary-400 bg-primary-100 text-primary-900' : 'border-slate-200 hover:bg-primary-50'}" aria-pressed={i18n.locale === l} onclick={() => { setLocale(l); langEl?.close(); }}>
							<img src="/flags/{flags[l]}.svg" alt="" class="h-6 w-8 rounded object-cover ring-1 ring-slate-200" /><span class="flex-1">{localeNames[l]}</span>{#if i18n.locale === l}<i class="icon-check text-base"></i>{/if}
						</button>
					{/each}
				</div>
			</div>
		</dialog>
	</div>
</QueryClientProvider>
