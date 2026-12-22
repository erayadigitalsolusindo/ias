// Membuat installer aplikasi desktop dengan nama, ikon, dan alamat klien, tanpa mengubah berkas di repo.
// Pakai: cd source/web && node scripts/build-desktop-brand.mjs --name "Klien Finance" --url https://keuangan.klien.co.id --icon logo-persegi.png --id id.co.klien.finance
// Opsional: --update-url https://<host>/latest.json (tanpa ini pembaruan otomatis mati) · --dry (siapkan berkas saja, tanpa build)
import { execFileSync } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { parseArgs } from 'node:util';

const die = (m) => { console.error(m); process.exit(1); };
const { values: a } = parseArgs({ options: { name: { type: 'string' }, url: { type: 'string' }, icon: { type: 'string' }, id: { type: 'string' }, 'update-url': { type: 'string' }, dry: { type: 'boolean' } } });
if (!a.name || !a.url || !a.icon || !a.id) die('Wajib: --name, --url, --icon, --id. Contoh ada di awal berkas ini.');
if (!/^[\p{L}\p{N} .-]{1,40}$/u.test(a.name)) die('--name hanya huruf, angka, spasi, titik, atau tanda hubung (maks 40).'); // menjadi nama berkas .exe
if (!/^[a-z][a-z0-9-]*(\.[a-z0-9-]+){2,}$/i.test(a.id)) die('--id berbentuk id.co.klien.finance.');
const url = new URL(a.url);
if (!/^https?:$/.test(url.protocol)) die('--url harus http(s).');

const base = JSON.parse(readFileSync('src-tauri/tauri.conf.json', 'utf8'));
if (a.id === base.identifier) die('--id tidak boleh sama dengan aplikasi IAS: keduanya akan saling menimpa.');
const out = resolve('src-tauri/target/brand', a.id);
mkdirSync(`${out}/shell`, { recursive: true });

// Layar alamat: nama klien, dan alamatnya sudah terisi. Ctrl+Alt+G tetap bisa menggantinya.
let html = readFileSync('src-tauri/shell/index.html', 'utf8');
const swap = (from, to) => { if (!html.includes(from)) die(`shell/index.html berubah, tidak menemukan: ${from}`); html = html.replaceAll(from, () => to); };
swap('IAS - Intelligent Accounting System', a.name);
swap('alamat IAS perusahaan Anda', `alamat ${a.name}`);
swap('ias.contoh.co.id', url.host);
swap('localStorage.getItem(KEY)', `(localStorage.getItem(KEY) ?? ${JSON.stringify(url.origin)})`);
writeFileSync(`${out}/shell/index.html`, html);

const tauri = (...args) => execFileSync('bunx', ['tauri', ...args], { stdio: 'inherit' });
tauri('icon', resolve(a.icon), '-o', `${out}/icons`); // PNG persegi berlatar transparan

const update = a['update-url'];
writeFileSync(`${out}/tauri.brand.json`, JSON.stringify({
	productName: a.name,
	identifier: a.id,
	build: { frontendDist: `${out}/shell` },
	app: { windows: base.app.windows.map((w) => ({ ...w, title: a.name })) }, // userAgent IASkuDesktop ikut terbawa: dipakai hak akses perangkat
	bundle: { publisher: a.name, icon: base.bundle.icon.map((i) => `${out}/${i}`), createUpdaterArtifacts: !!update },
	plugins: { updater: { endpoints: update ? [update] : [] } } // kosong: jangan sampai aplikasi klien diperbarui menjadi IAS
}, null, '\t'));
if (a.dry) console.log(`Disiapkan: ${out}`);
else {
	tauri('build', '--config', `${out}/tauri.brand.json`);
	console.log(`Installer: src-tauri/target/release/bundle/nsis/${a.name}_${base.version}_x64-setup.exe`);
}
