# Cek lokal = CI. Jalankan dari root repo: powershell -File scripts/ci.ps1
$ErrorActionPreference = 'Stop'
function Step($name, $dir, $cmd) {
  Write-Host "== $name" -ForegroundColor Cyan
  Push-Location $dir; try { & $cmd[0] $cmd[1..($cmd.Length-1)]; if ($LASTEXITCODE) { throw "$name gagal" } } finally { Pop-Location }
}
Step 'go build' source/backend @('go','build','./...')
Step 'go vet'   source/backend @('go','vet','./...')
Step 'go test'  source/backend @('go','test','-count=1','./...')
Step 'svelte-check' source/web @('bun','run','check')
Step 'bun test' source/web @('bun','test','src')
Step 'web build' source/web @('bun','run','build')
if (-not $env:TEST_DATABASE_URL) { Write-Warning 'TEST_DATABASE_URL kosong: test RLS di-SKIP (belum terbukti).' }
