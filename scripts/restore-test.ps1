# Uji pulih: cadangan baru (atau -File) dipulihkan ke DB sementara, lalu diperiksa:
# jumlah baris tabel kunci sama dengan sumber, RLS aktif di semua tabel ber-company_id, dan siak_app (non-pemilik) tanpa konteks tenant melihat 0 baris.
param([string]$Container = 'siak-postgres-1', [string]$Db = 'siak', [string]$User = 'siak', [string]$File = '')
$ErrorActionPreference = 'Stop'
$tmp = "${Db}_restore_test"
$sw = [Diagnostics.Stopwatch]::StartNew()
if (-not $File) { $File = & "$PSScriptRoot/backup.ps1" -Container $Container -Db $Db -User $User -OutDir (Join-Path $env:TEMP 'siak-restore-test') | Select-Object -Last 1 }
function Psql($db, $sql, $as = $User) { $r = docker exec $Container psql -U $as -d $db -At -c $sql; if ($LASTEXITCODE) { throw "psql gagal: $sql" }; $r }
try {
  docker cp $File "${Container}:/tmp/restore.dump" | Out-Null
  Psql $Db "DROP DATABASE IF EXISTS $tmp" | Out-Null
  Psql $Db "CREATE DATABASE $tmp OWNER $User" | Out-Null
  docker exec $Container pg_restore -U $User -d $tmp --exit-on-error /tmp/restore.dump; if ($LASTEXITCODE) { throw 'pg_restore gagal' }
  $fail = @()
  foreach ($t in 'accounts','companies','company_members','gl_accounts','journals','journal_lines','activity_log') {
    $a = Psql $Db "SELECT count(*) FROM $t"; $b = Psql $tmp "SELECT count(*) FROM $t"
    if ($a -ne $b) { $fail += "$t sumber=$a pulih=$b" }
  }
  $noRls = Psql $tmp "SELECT string_agg(c.relname, ',') FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'company_id' AND NOT a.attisdropped WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace AND NOT c.relrowsecurity AND c.relname NOT IN ('companies','company_members','invitations','auth_sessions')"
  if ($noRls) { $fail += "RLS mati: $noRls" }
  $visible = Psql $tmp "SELECT count(*) FROM journals" 'siak_app'
  if ($visible -ne '0') { $fail += "siak_app tanpa konteks melihat $visible jurnal" }
  if ($fail) { throw ("Uji pulih GAGAL: " + ($fail -join '; ')) }
  "Uji pulih LULUS dalam $([int]$sw.Elapsed.TotalSeconds) detik (file: $File)"
} finally {
  docker exec $Container rm -f /tmp/restore.dump | Out-Null
  Psql $Db "DROP DATABASE IF EXISTS $tmp" | Out-Null
}
