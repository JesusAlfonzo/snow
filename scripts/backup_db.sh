#!/usr/bin/env bash
# Respaldo comprimido de PostgreSQL para Snow (sin comandos destructivos).
# Uso: ./scripts/backup_db.sh
# Cron diario sugerido (Ubuntu Linux, 03:00 AM):
#   0 3 * * * cd /ruta/a/snow && ./scripts/backup_db.sh >> ./backups/backup.log 2>&1

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

if [[ -f "${PROJECT_ROOT}/.env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source "${PROJECT_ROOT}/.env"
  set +a
fi

CONTAINER_NAME="${POSTGRES_CONTAINER:-snow_postgres}"
PG_USER="${POSTGRES_USER:-snow}"
PG_DB="${POSTGRES_DB:-snow_db}"
BACKUP_DIR="${PROJECT_ROOT}/backups"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-14}"

mkdir -p "${BACKUP_DIR}"

TIMESTAMP="$(date -u +"%Y%m%d_%H%M%S")"
BACKUP_FILE="${BACKUP_DIR}/${PG_DB}_${TIMESTAMP}.sql.gz"
TMP_FILE="${BACKUP_FILE}.tmp"

cleanup() {
  if [[ -f "${TMP_FILE}" ]]; then
    rm -f "${TMP_FILE}"
  fi
}
trap cleanup ERR

echo "[$(date -u +"%Y-%m-%dT%H:%M:%SZ")] Iniciando respaldo de '${PG_DB}' desde contenedor '${CONTAINER_NAME}'..."

docker exec "${CONTAINER_NAME}" pg_dump -U "${PG_USER}" -d "${PG_DB}" --no-owner --no-acl \
  | gzip -9 > "${TMP_FILE}"

mv "${TMP_FILE}" "${BACKUP_FILE}"

# Rotación automática: conserva solo los últimos RETENTION_DAYS días
find "${BACKUP_DIR}" -type f -name "${PG_DB}_*.sql.gz" -mtime +"${RETENTION_DAYS}" -delete

BACKUP_SIZE="$(du -h "${BACKUP_FILE}" | cut -f1)"
echo "[$(date -u +"%Y-%m-%dT%H:%M:%SZ")] Respaldo completado: ${BACKUP_FILE} (${BACKUP_SIZE}). Retención: ${RETENTION_DAYS} días."
