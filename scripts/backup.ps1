# Backup harian PostgreSQL (dev/lokal): pg_dump format custom di dalam container, disalin ke backups/, retensi N hari.
# Jadwalkan dengan Task Scheduler (harian). Staging memakai sidecar backup di docker-compose.staging.yml.
param([string]$Container = 'siak-postgres-1', [string]$Db = 'siak', [string]$User = 'siak', [string]$OutDir = 'backups', [int]$KeepDays = 14)
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force $OutDir | Out-Null
$name = "$Db-$(Get-Date -Format 'yyyyMMdd-HHmmss').dump"
docker exec $Container pg_dump -U $User -Fc -f "/tmp/$name" $Db; if ($LASTEXITCODE) { throw 'pg_dump gagal' }
docker cp "${Container}:/tmp/$name" (Join-Path $OutDir $name); if ($LASTEXITCODE) { throw 'docker cp gagal' }
docker exec $Container rm "/tmp/$name" | Out-Null
Get-ChildItem $OutDir -Filter "$Db-*.dump" | Where-Object LastWriteTime -lt (Get-Date).AddDays(-$KeepDays) | Remove-Item -Force
(Join-Path $OutDir $name)
