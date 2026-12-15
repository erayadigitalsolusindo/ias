# Latihan PITR (point-in-time recovery) end-to-end di stack PostgreSQL terpisah.
# Tidak menyentuh container dev (siak-postgres-1). Yang diuji: data -> base backup -> perubahan -> waktu target
# -> data dihancurkan -> pulih dari base backup + arsip WAL (/wal) ke recovery_target_time -> verifikasi jumlah
# baris dan RLS. RTO diukur (detik) dari mulai pulih sampai verifikasi lulus. Container & volume dihapus di akhir.
#
# Pemakaian (PowerShell, dari root repo):  powershell -File scripts/pitr-test.ps1
# Butuh: docker, go (untuk menjalankan migration sebagai pemilik). Prosedur manual: source/deploy/staging/PITR.md.
param(
  [string]$Container = 'siak-pitr-pg',
  [int]$Port = 5499,
  [string]$PgPass = 'siak_pitr_dev',   # sandi sekali pakai, container & volume dibuang di akhir
  [string]$AppPass = 'siak_pitr_app'
)
# 'Continue': perintah native (docker/psql) menulis progres ke stderr; setiap panggilan diperiksa lewat $LASTEXITCODE.
$ErrorActionPreference = 'Continue'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$dataVol = "$Container-data"
$walVol = "$Container-wal"
$initdb = (Join-Path $root 'source/deploy/initdb')
$helper = Join-Path $env:TEMP "$Container-restore.sh"

$A = '33333333-3333-3333-3333-333333333301'
$B = '33333333-3333-3333-3333-333333333302'

function Log($m) { Write-Host ("[{0:HH:mm:ss}] {1}" -f (Get-Date), $m) }

function Sql([string]$q, [string]$as = 'siak', [string]$pw = $PgPass) {
  $out = docker exec -e "PGPASSWORD=$pw" $Container psql -U $as -d siak -At -v ON_ERROR_STOP=1 -c $q 2>$null
  if ($LASTEXITCODE) { throw "psql gagal: $q" }
  return (($out | Where-Object { $_ -ne '' }) | Select-Object -Last 1)
}

function SqlFile([string]$text) {
  $text | docker exec -i -e "PGPASSWORD=$PgPass" $Container psql -U siak -d siak -q -v ON_ERROR_STOP=1 2>$null
  if ($LASTEXITCODE) { throw 'psql (skrip) gagal' }
}

function Wait-Db([int]$Seconds = 90) {
  $deadline = (Get-Date).AddSeconds($Seconds)
  while ((Get-Date) -lt $deadline) {
    try { if ((Sql "SELECT 1 FROM pg_roles WHERE rolname = 'siak_app'") -eq '1') { return } } catch {}
    Start-Sleep -Milliseconds 500
  }
  throw "PostgreSQL tidak siap dalam $Seconds detik"
}

function Run-Pg {
  docker run -d --name $Container -p "127.0.0.1:${Port}:5432" `
    -e POSTGRES_USER=siak -e "POSTGRES_PASSWORD=$PgPass" -e POSTGRES_DB=siak `
    -e "SIAK_APP_PASSWORD=$AppPass" -e ENABLE_REPLICATION_HBA=1 `
    -v "${dataVol}:/var/lib/postgresql/data" -v "${walVol}:/wal" `
    -v "${initdb}:/docker-entrypoint-initdb.d:ro" `
    postgres:16-alpine postgres -c wal_level=replica -c archive_mode=on `
    -c 'archive_command=test ! -f /wal/%f && cp %p /wal/%f' | Out-Null
  if ($LASTEXITCODE) { throw 'docker run gagal' }
}

function Wait-Archived([int]$Before, [string]$Segment) {
  $deadline = (Get-Date).AddSeconds(60)
  while ((Get-Date) -lt $deadline) {
    if ([int](Sql 'SELECT archived_count FROM pg_stat_archiver') -gt $Before) { return }
    Start-Sleep -Milliseconds 500
  }
  throw "WAL setelah $Segment tidak terarsip ke /wal dalam 60 detik"
}

$stopwatch = $null
try {
  # 0. Bersihkan sisa percobaan sebelumnya (hanya nama container/volume milik skrip ini).
  docker rm -f $Container 2>$null | Out-Null
  docker volume rm $dataVol $walVol 2>$null | Out-Null
  docker volume create $dataVol | Out-Null
  docker volume create $walVol | Out-Null
  docker run --rm -v "${walVol}:/wal" alpine:3.20 chown 70:70 /wal | Out-Null
  if ($LASTEXITCODE) { throw 'gagal menyiapkan volume WAL' }

  # 1. PostgreSQL + arsip WAL.
  Log 'mulai PostgreSQL (arsip WAL aktif)'
  Run-Pg
  Wait-Db

  # 2. Skema aplikasi asli (termasuk RLS) lewat migration pemilik.
  Log 'jalankan migration sebagai pemilik'
  Push-Location (Join-Path $root 'source/backend')
  $oldDsn = $env:DATABASE_OWNER_URL
  $env:DATABASE_OWNER_URL = "postgres://siak:${PgPass}@127.0.0.1:${Port}/siak?sslmode=disable"
  go run ./cmd/migrate 2>&1 | ForEach-Object { Write-Host "  $_" }
  $migrateCode = $LASTEXITCODE
  $env:DATABASE_OWNER_URL = $oldDsn
  Pop-Location
  if ($migrateCode) { throw 'migration gagal' }

  # 3. Data awal (batch A): perusahaan 1 dengan 1000 jurnal, perusahaan 2 dengan 10 jurnal.
  Log 'buat data awal (batch A)'
  SqlFile @"
INSERT INTO accounts (id, email, name) VALUES ('11111111-1111-1111-1111-111111111111','pitr@example.test','PITR');
INSERT INTO organizations (id, name) VALUES ('22222222-2222-2222-2222-222222222222','PITR Org');
INSERT INTO companies (id, organization_id, name) VALUES ('$A','22222222-2222-2222-2222-222222222222','PITR Satu'), ('$B','22222222-2222-2222-2222-222222222222','PITR Dua');
INSERT INTO gl_accounts (company_id, code, name, class) VALUES ('$A','1-1000','Kas','asset'), ('$B','1-1000','Kas','asset');
INSERT INTO journals (company_id, journal_date, memo) SELECT '$A','2026-12-01','batch-A #'||g FROM generate_series(1,1000) g;
INSERT INTO journals (company_id, journal_date, memo) SELECT '$B','2026-12-01','batch-A2 #'||g FROM generate_series(1,10) g;
"@
  Log ("baris awal: " + (Sql 'SELECT count(*) FROM journals'))

  # 4. Base backup fisik (sama seperti sidecar backup, -Ft -z) + checkpoint.
  Log 'ambil base backup ke /wal/base1'
  docker exec -e "PGPASSWORD=$PgPass" -u postgres $Container pg_basebackup -h 127.0.0.1 -U siak -D /wal/base1 -Ft -z -X none
  if ($LASTEXITCODE) { throw 'pg_basebackup gagal' }

  # 5. Perubahan setelah base backup (batch B), lalu WAL dipaksa pindah segmen dan diarsip.
  Log 'buat perubahan batch B (500 jurnal) + archive WAL'
  SqlFile "INSERT INTO journals (company_id, journal_date, memo) SELECT '$A','2026-12-02','batch-B #'||g FROM generate_series(1,500) g;"
  Sql 'CHECKPOINT' | Out-Null
  $archived = [int](Sql 'SELECT archived_count FROM pg_stat_archiver')
  $seg = Sql 'SELECT pg_switch_wal()'
  Wait-Archived $archived $seg

  # 6. Catat waktu target, lalu perubahan yang TIDAK boleh ikut pulih (batch C).
  $target = (Sql "SELECT to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US') || '+00'").Trim()
  Start-Sleep -Milliseconds 1200
  Log "recovery_target_time = $target"
  SqlFile "INSERT INTO journals (company_id, journal_date, memo) SELECT '$A','2026-12-03','batch-C #'||g FROM generate_series(1,500) g;"
  Log ("baris sebelum bencana: " + (Sql 'SELECT count(*) FROM journals'))

  # 7. Bencana: skema dihancurkan (data hilang semua).
  Log 'hancurkan data (DROP SCHEMA public CASCADE)'
  SqlFile 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
  Sql 'SELECT 1' | Out-Null
  docker stop $Container | Out-Null
  docker rm $Container | Out-Null

  # 8. Pulih: data dir dikosongkan, base backup diekstrak, restore_command dari /wal, target waktu dipasang.
  $stopwatch = [Diagnostics.Stopwatch]::StartNew()
  Log 'pulihkan: ekstrak base backup + recovery.signal'
  $sh = @'
#!/bin/sh
set -e
target="$1"
find /data -mindepth 1 -delete
cd /data
tar -xzf /wal/base1/base.tar.gz
chown -R 70:70 /data
cat >> /data/postgresql.auto.conf <<EOF
restore_command = 'cp /wal/%f %p'
recovery_target_time = '$target'
recovery_target_action = 'promote'
EOF
: > /data/recovery.signal
echo restore-prepared
'@ -replace "`r`n", "`n"
  [IO.File]::WriteAllText($helper, $sh + "`n", (New-Object System.Text.UTF8Encoding($false)))
  docker run --rm -v "${dataVol}:/data" -v "${walVol}:/wal" -v "${helper}:/helper.sh:ro" alpine:3.20 sh /helper.sh $target
  if ($LASTEXITCODE) { throw 'penyiapan pulih gagal' }

  # 9. Nyalakan lagi; tunggu sampai recovery selesai (pg_is_in_recovery() = false).
  Run-Pg
  $deadline = (Get-Date).AddSeconds(180)
  while ((Get-Date) -lt $deadline) {
    try { if ((Sql 'SELECT pg_is_in_recovery()' 'siak' $PgPass) -eq 'f') { break } } catch {}
    Start-Sleep -Milliseconds 700
  }
  if ((Sql 'SELECT pg_is_in_recovery()') -ne 'f') { throw 'promosi recovery tidak selesai' }
  $rto = [int]$stopwatch.Elapsed.TotalSeconds

  # 10. Verifikasi: jumlah baris sesuai titik waktu, batch C tidak ada, RLS tetap berlaku.
  Log 'verifikasi hasil pulih'
  $fail = @()
  # Catatan: variabel PowerShell tidak peka huruf besar-kecil, jadi jangan pakai $a/$b untuk id perusahaan.
  $cntA = [int](Sql "SELECT count(*) FROM journals WHERE company_id = '$A'")
  $cntB = [int](Sql "SELECT count(*) FROM journals WHERE company_id = '$B'")
  $cntAll = [int](Sql 'SELECT count(*) FROM journals')
  $cntC = [int](Sql "SELECT count(*) FROM journals WHERE memo LIKE 'batch-C%'")
  $cntAcct = [int](Sql 'SELECT count(*) FROM accounts')
  if ($cntA -ne 1500) { $fail += "perusahaan 1 = $cntA (harap 1500: 1000 batch-A + 500 batch-B)" }
  if ($cntB -ne 10) { $fail += "perusahaan 2 = $cntB (harap 10)" }
  if ($cntAll -ne 1510) { $fail += "total jurnal = $cntAll (harap 1510)" }
  if ($cntC -ne 0) { $fail += "batch-C ikut pulih ($cntC baris) - target waktu tidak dipatuhi" }
  if ($cntAcct -ne 1) { $fail += "akun = $cntAcct (harap 1)" }
  $cntNoCtx = [int](Sql 'SELECT count(*) FROM journals' 'siak_app' $AppPass)
  if ($cntNoCtx -ne 0) { $fail += "siak_app tanpa konteks melihat $cntNoCtx jurnal (RLS bocor)" }
  $ctxOut = docker exec -e "PGPASSWORD=$AppPass" $Container psql -U siak_app -d siak -At -v ON_ERROR_STOP=1 `
    -c "SELECT set_config('app.company_id','$A',false)" -c 'SELECT count(*) FROM journals' 2>&1
  if ($LASTEXITCODE) { $fail += 'psql konteks tenant gagal: ' + ($ctxOut -join ' ') }
  $cntCtxA = [int](($ctxOut | Where-Object { $_ -match '^\d+$' }) | Select-Object -Last 1)
  if ($cntCtxA -ne 1500) { $fail += "siak_app dengan konteks perusahaan 1 melihat $cntCtxA (harap 1500)" }
  $noRls = Sql "SELECT string_agg(c.relname, ',') FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'company_id' AND NOT a.attisdropped WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace AND NOT c.relrowsecurity AND c.relname NOT IN ('companies','company_members','invitations','auth_sessions')"
  if ($noRls) { $fail += "RLS mati: $noRls" }
  if ($fail) { throw ('Latihan PITR GAGAL: ' + ($fail -join '; ')) }

  Log 'hasil: 1000 batch-A + 500 batch-B dipulihkan, 500 batch-C tidak; RLS utuh.'
  Log "RTO terukur: $rto detik (mulai ekstrak base backup sampai promosi + verifikasi)"
  "Latihan PITR LULUS. RTO $rto detik. Target waktu: $target."
} finally {
  docker rm -f $Container 2>$null | Out-Null
  docker volume rm $dataVol $walVol 2>$null | Out-Null
  Remove-Item $helper -Force -ErrorAction SilentlyContinue
}
