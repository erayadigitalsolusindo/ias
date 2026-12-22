// Batas waktu tanpa aktivitas (lamanya diatur tiap akun di Profil). Batas dan waktu aktivitas terakhir disimpan di localStorage supaya semua jendela (iframe) dan tab berbagi satu hitungan.
// shortcut: hanya ditegakkan di peramban; refresh token server tetap 30 hari. Tegakkan juga di /api/auth/refresh bila kebijakan keamanan mewajibkan.
const KEY = 'lastActive', LIMIT = 'idleMinutes';

/** Sisa detik sebelum sesi habis. Belum ada catatan (0) = hitungan baru dimulai. */
export const secondsLeft = (last: number, now: number, limit: number) => (last ? Math.min(Math.max(Math.ceil((last - now) / 1000 + limit), 0), limit) : limit);
export const mmss = (s: number) => `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;

export const setIdleMinutes = (m: number) => localStorage.setItem(LIMIT, String(m));
export const resetIdle = () => localStorage.setItem(KEY, String(Date.now()));
export const clearIdle = () => localStorage.removeItem(KEY);
export function idleLeft() {
	const last = Number(localStorage.getItem(KEY));
	if (!last) resetIdle();
	return secondsLeft(last, Date.now(), (Number(localStorage.getItem(LIMIT)) || 15) * 60);
}

let wrote = 0;
/** Dipanggil tiap ada aktivitas. Sesi yang sudah habis tidak hidup lagi hanya karena mouse bergerak (mis. laptop baru bangun). */
export function touchIdle() {
	const now = Date.now();
	if (Math.abs(now - wrote) < 1000 || !idleLeft()) return;
	wrote = now;
	resetIdle();
}
