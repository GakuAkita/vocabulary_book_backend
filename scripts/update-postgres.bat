@echo off
rem Update Postgres to the newest minor version of its tag (e.g. postgres:18 -> latest 18.x).
rem For your Windows PC (development: docker-compose.yml + docker-compose.override.yml).
rem Run:  scripts\update-postgres.bat   (or double-click it)
rem
rem Steps: show version -> back up -> pull image -> restart db only if the image changed -> show version.
rem Stops at the first failure, so nothing is updated without a successful backup.
setlocal

rem Project root, wherever the script is called from.
cd /d "%~dp0.."

rem --- 1. Current state ---------------------------------------------------------
set "CID="
for /f %%i in ('docker compose ps -q db') do set "CID=%%i"
if not defined CID (
  echo ERROR: db container is not running. Start it first: docker compose up -d db
  goto :fail
)
for /f %%i in ('docker inspect --format "{{.Config.Image}}" %CID%') do set "IMAGE=%%i"
for /f %%i in ('docker inspect --format "{{.Image}}" %CID%') do set "OLD_ID=%%i"

echo == Current version (%IMAGE%)
docker compose exec -T db postgres --version || goto :fail

rem --- 2. Backup ----------------------------------------------------------------
if not exist backups mkdir backups
for /f %%i in ('powershell -NoProfile -Command "Get-Date -Format yyyy-MM-dd_HHmmss"') do set "TS=%%i"
set "FILE=backups\db-%TS%.dump"
echo == Backing up to %FILE%
rem $POSTGRES_USER / $POSTGRES_DB are expanded by sh inside the container (cmd ignores $).
rem cmd's ">" writes the binary dump unchanged (PowerShell 5.1's ">" would corrupt it).
docker compose exec -T db sh -c "pg_dump -U $POSTGRES_USER -Fc $POSTGRES_DB" > "%FILE%" || goto :fail
for %%A in ("%FILE%") do if %%~zA LSS 1 (
  echo ERROR: backup is empty, aborting.
  goto :fail
)
for %%A in ("%FILE%") do echo    %%~zA bytes written

rem --- 3. Pull ------------------------------------------------------------------
echo == Pulling newest %IMAGE%
docker compose pull db || goto :fail
for /f %%i in ('docker image inspect --format "{{.Id}}" %IMAGE%') do set "NEW_ID=%%i"

if "%OLD_ID%"=="%NEW_ID%" (
  echo == Already up to date. Nothing restarted.
  goto :done
)

rem --- 4. Restart with the new image --------------------------------------------
echo == New image found, recreating db (data in postgres-data\ is kept)
rem --wait: return only once the healthcheck passes
docker compose up -d --wait db || goto :fail

echo == New version
docker compose exec -T db postgres --version
echo == Done. Backup: %FILE%
goto :done

:fail
echo.
echo FAILED - see the message above. Nothing after the failed step was run.
pause
exit /b 1

:done
pause
exit /b 0
