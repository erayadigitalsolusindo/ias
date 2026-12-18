// Membuat latest.json (manifest tauri-plugin-updater) dari hasil `tauri build` yang sudah ditandatangani.
// Pakai: cd source/web && node scripts/make-update-manifest.mjs <url-unduh-exe>
// Unggah installer .exe + latest.json ini ke alamat yang sama dengan `plugins.updater.endpoints`
// di src-tauri/tauri.conf.json.
import { readFileSync, writeFileSync } from 'node:fs';

const url = process.argv[2];
if (!url) {
	console.error('Pakai: node scripts/make-update-manifest.mjs <url-unduh-installer.exe>');
	process.exit(1);
}

const conf = JSON.parse(readFileSync('src-tauri/tauri.conf.json', 'utf8'));
const version = conf.version;
const bundleDir = 'src-tauri/target/release/bundle/nsis';
const exeName = `${conf.productName}_${version}_x64-setup.exe`;
const signature = readFileSync(`${bundleDir}/${exeName}.sig`, 'utf8').trim();

const manifest = {
	version,
	notes: '',
	pub_date: new Date().toISOString(),
	platforms: {
		'windows-x86_64': { signature, url }
	}
};

writeFileSync(`${bundleDir}/latest.json`, JSON.stringify(manifest, null, 2));
console.log(`Ditulis: ${bundleDir}/latest.json`);
console.log(`Unggah berdua: ${exeName} dan latest.json ke ${url.replace(exeName, '')}`);
