/** Masuk layar penuh. Harus dipanggil dari aksi pengguna; penolakan peramban diabaikan. */
export async function enterFull() {
	sessionStorage.setItem('fsHint', '1');
	try {
		await document.documentElement.requestFullscreen();
		// Chrome/Edge: Esc diteruskan ke halaman, jadi konfirmasi keluar bisa ditampilkan (tahan Esc tetap keluar paksa).
		await (navigator as unknown as { keyboard?: { lock?: (k: string[]) => Promise<void> } }).keyboard?.lock?.(['Escape']);
	} catch {
		/* ditolak peramban: tetap di mode biasa */
	}
}
