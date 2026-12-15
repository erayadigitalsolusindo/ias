#!/bin/sh
# Hanya bila ENABLE_REPLICATION_HBA=1 (staging): izinkan pg_basebackup dari sidecar backup di jaringan compose.
[ "$ENABLE_REPLICATION_HBA" = 1 ] && echo "host replication siak 0.0.0.0/0 scram-sha-256" >> "$PGDATA/pg_hba.conf"
exit 0
