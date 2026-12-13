@echo off
rem Development helper (Windows). Uses docker-compose.yml + docker-compose.override.yml.
rem
rem   dev            Start db (waits until healthy), then build + run backend with its output shown
rem   dev down       Stop and remove the containers (data in postgres-data\ is kept)
rem   dev logs       Follow logs of all services (Ctrl+C to stop following)
rem   dev psql       Open a psql shell in the database as the admin user
rem   dev prodconfig Show the merged prod config (docker-compose.yml + docker-compose.prod.yml)
rem   dev help       Show this help
setlocal

rem Project root = folder of this script, wherever it is called from.
cd /d "%~dp0"

set "CMD=%~1"
if "%CMD%"=="" set "CMD=up"

if /i "%CMD%"=="help" goto :help
if /i "%CMD%"=="-h"   goto :help

call :check_env    || goto :fail

rem Only reads the YAML files, so Docker Desktop doesn't need to be running.
if /i "%CMD%"=="prodconfig" goto :prodconfig

call :check_docker || goto :fail

if /i "%CMD%"=="up"   goto :up
if /i "%CMD%"=="down" goto :down
if /i "%CMD%"=="logs" goto :logs
if /i "%CMD%"=="psql" goto :psql

echo Unknown command: %CMD%
goto :help

rem ============================================================================
:up
echo == Starting database (waits for the healthcheck)
docker compose up -d --wait db || goto :fail
echo == Database is ready on localhost:5432
echo == Building and running backend
rem Attached (no -d), so you see the backend's output. Ctrl+C stops it.
docker compose up --build backend || goto :fail
exit /b 0

:down
docker compose down || goto :fail
exit /b 0

:logs
docker compose logs -f
exit /b 0

:psql
rem $POSTGRES_USER / $POSTGRES_DB are expanded by sh inside the container (cmd ignores $).
docker compose exec db sh -c "psql -U $POSTGRES_USER $POSTGRES_DB" || goto :fail
exit /b 0

:prodconfig
rem Explicit -f files = the override file is NOT loaded, same as on the Pi.
docker compose -f docker-compose.yml -f docker-compose.prod.yml config || goto :fail
exit /b 0

rem ============================================================================
:check_env
if exist .env exit /b 0
echo .env not found. Creating it from .env.example ...
copy /y .env.example .env >nul || exit /b 1
echo.
echo Edit .env and set real values (users and passwords), then run dev again.
exit /b 1

:check_docker
docker info >nul 2>&1 && exit /b 0
echo Docker is not running. Starting Docker Desktop ...
if not exist "%ProgramFiles%\Docker\Docker\Docker Desktop.exe" (
  echo Could not find Docker Desktop. Please start it manually.
  exit /b 1
)
start "" "%ProgramFiles%\Docker\Docker\Docker Desktop.exe"
rem Wait up to ~2 minutes for the engine to answer.
for /l %%i in (1,1,60) do (
  timeout /t 2 /nobreak >nul
  docker info >nul 2>&1 && (echo Docker is ready. & exit /b 0)
)
echo Docker did not start within 2 minutes.
exit /b 1

rem ============================================================================
:help
echo Usage: dev [command]
echo.
echo   (none)   Start db, then build and run backend with its output shown
echo   down     Stop and remove containers (data in postgres-data\ is kept)
echo   logs     Follow logs of all services
echo   psql     Open a psql shell in the database (admin user)
echo   prodconfig  Show the merged prod config (no override file)
echo   help     Show this help
exit /b 0

:fail
echo.
echo FAILED - see the message above.
pause
exit /b 1
