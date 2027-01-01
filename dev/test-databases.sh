#!/bin/bash
# Throwaway database servers for the tests, without Docker, root or installed packages. For Debian or Ubuntu on amd64;
# elsewhere start MariaDB, MySQL and PostgreSQL as .github/workflows/check.yml does and set the FFD_TEST_ variables.
# What it downloads stays in FFD_TEST_TOOLS, by default below ~/.cache/fit-for-duty.
#   dev/test-databases.sh fetch    download the Debian packages and MySQL once
#   dev/test-databases.sh start    start fresh servers on loopback and print the variables for go test
#   dev/test-databases.sh stop
set -euo pipefail
export PATH=$PATH:/usr/sbin:/sbin
base=${FFD_TEST_TOOLS:-${XDG_CACHE_HOME:-$HOME/.cache}/fit-for-duty/test-databases}
root=$base/root run=$base/run
mysql_version=8.4.9
lib=$root/usr/lib/x86_64-linux-gnu
pg=$root/usr/lib/postgresql/17/bin
password=test

fetch() {
  mkdir -p "$base"/{debs/partial,state,root,mysql}
  cp /var/lib/dpkg/status "$base/state/status"
  apt-get -q --download-only --yes --no-install-recommends -o Dir::State::status="$base/state/status" \
    -o Dir::Cache::archives="$base/debs" -o Debug::NoLocking=1 install mariadb-server-core mariadb-client-core postgresql-17 libaio1t64 qemu-user
  for deb in "$base"/debs/*.deb; do dpkg-deb -x "$deb" "$root"; done
  # MySQL wants libaio under its old name; Debian only renamed it. It may already be installed on the host.
  for aio in "$lib/libaio.so.1t64" /usr/lib/x86_64-linux-gnu/libaio.so.1t64; do [ ! -e "$aio" ] || { ln -sf "$aio" "$lib/libaio.so.1"; break; }; done
  curl -fsSL "https://cdn.mysql.com/archives/mysql-8.4/mysql-$mysql_version-linux-glibc2.28-x86_64-minimal.tar.xz" |
    tar -xJ --strip-components=1 --no-same-owner -C "$base/mysql"
}

wait_for() { for _ in $(seq 60); do (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null && return; sleep 0.5; done; echo "port $1 does not open" >&2; exit 1; }

start() {
  stop
  mkdir -p "$run"/{mariadb,mysql}
  export LD_LIBRARY_PATH=$lib
  "$root/usr/bin/mariadb-install-db" --no-defaults --basedir="$root/usr" --datadir="$run/mariadb" --auth-root-authentication-method=normal >"$run/mariadb.log" 2>&1
  printf "ALTER USER root@localhost IDENTIFIED BY '%s';\nCREATE OR REPLACE USER root@'127.0.0.1' IDENTIFIED BY '%s';\nGRANT ALL ON *.* TO root@'127.0.0.1' WITH GRANT OPTION;\n" $password $password >"$run/mariadb.sql"
  "$root/usr/sbin/mariadbd" --no-defaults --basedir="$root/usr" --datadir="$run/mariadb" --socket="$run/mariadb.sock" --pid-file="$run/mariadb.pid" \
    --bind-address=127.0.0.1 --port=3307 --skip-name-resolve --init-file="$run/mariadb.sql" >>"$run/mariadb.log" 2>&1 &
  echo $password >"$run/password"
  "$pg/initdb" -D "$run/postgres" -U root --pwfile="$run/password" -A scram-sha-256 -E UTF8 --locale=C.UTF-8 -L "$root/usr/share/postgresql/17" >"$run/postgres.log" 2>&1
  "$pg/postgres" -D "$run/postgres" -h 127.0.0.1 -p 5433 -k "$run" >>"$run/postgres.log" 2>&1 &
  echo $! >"$run/postgres.pid"
  "$base/mysql/bin/mysqld" --no-defaults --initialize-insecure --basedir="$base/mysql" --datadir="$run/mysql" >"$run/mysql.log" 2>&1
  printf "ALTER USER root@localhost IDENTIFIED BY '%s';\nCREATE USER root@'127.0.0.1' IDENTIFIED BY '%s';\nGRANT ALL ON *.* TO root@'127.0.0.1' WITH GRANT OPTION;\n" $password $password >"$run/mysql.sql"
  "$base/mysql/bin/mysqld" --no-defaults --basedir="$base/mysql" --datadir="$run/mysql" --socket="$run/mysql.sock" --pid-file="$run/mysql.pid" \
    --bind-address=127.0.0.1 --port=3308 --mysqlx=OFF --skip-name-resolve --init-file="$run/mysql.sql" >>"$run/mysql.log" 2>&1 &
  wait_for 3307; wait_for 3308; wait_for 5433
  echo "export FFD_TEST_MARIADB=127.0.0.1:3307 FFD_TEST_MYSQL=127.0.0.1:3308 FFD_TEST_POSTGRES=127.0.0.1:5433"
}

stop() {
  for name in mariadb mysql postgres; do
    [ ! -f "$run/$name.pid" ] || { pid=$(head -1 "$run/$name.pid"); kill -INT "$pid" 2>/dev/null || true; kill -TERM "$pid" 2>/dev/null || true
      for _ in $(seq 40); do kill -0 "$pid" 2>/dev/null || break; sleep 0.25; done; }
  done
  rm -rf "$run"
}

case "${1:-}" in fetch | start | stop) "$1" ;; *) sed -n '2,5p' "$0"; exit 2 ;; esac
