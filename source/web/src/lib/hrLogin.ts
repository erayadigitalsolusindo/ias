/**
 * SSO_PROVIDER=hr: halaman login langsung diteruskan ke Eraya HR. Tetap di IAS bila ada pesan galat (supaya tidak berputar),
 * diminta lewat ?lokal (jalan darurat owner), di dalam jendela (iframe HR diblokir), atau penerima undangan yang mungkin belum punya akun HR.
 */
export const LOCAL_LOGIN = '/login?lokal=1';
export const autoHr = (q: Pick<URLSearchParams, 'has'>, at: { loggedOut: boolean; framed: boolean; invited: boolean }) =>
	!q.has('error') && !q.has('lokal') && !at.loggedOut && !at.framed && !at.invited;
