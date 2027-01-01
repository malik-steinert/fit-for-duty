# Installing and running

Databases, settings, updates and backups. Part of the documentation of [Fit for Duty](../README.md).

## Install with Docker

You need [`docker-compose.yml`](../docker-compose.yml) and [`.env.example`](../.env.example):

<!-- tested: compose -->
```sh
mkdir fit-for-duty && cd fit-for-duty
files=https://raw.githubusercontent.com/malik-steinert/fit-for-duty/main
curl -fsSLo docker-compose.yml $files/docker-compose.yml
curl -fsSLo .env $files/.env.example && chmod 600 .env   # optional settings, nothing to fill in
docker compose up -d                                     # http://localhost:8080
```

Then open the address and create the first account, see [Accounts](accounts.md#accounts).

That is the default with SQLite. For another database, take one of these as your `docker-compose.yml` instead:

| File | Database | When |
|---|---|---|
| [`docker-compose.yml`](../docker-compose.yml) | SQLite, one file in `./config` | the default, enough for a household |
| [`compose/mariadb.yaml`](../compose/mariadb.yaml) | MariaDB | you prefer or already run MariaDB |
| [`compose/postgres.yaml`](../compose/postgres.yaml) | PostgreSQL | you prefer or already run PostgreSQL |

To build the image yourself instead of pulling it, clone the repository and run `docker build -t fit-for-duty .`, or
remove the `#` in front of `build: .` in `docker-compose.yml`.

The image runs on amd64 and arm64. It starts as root only to hand `/config` to `PUID:PGID` and then continues as that user. If you
set `user:` instead, it never is root and also works with `cap_drop: [ALL]` and `read_only: true`; the folder must then
already belong to that user.

Put it behind HTTPS before you open it to more than your own network. The reverse proxy should send `X-Forwarded-Proto`, so that
the login cookie is only sent over HTTPS.

## Install without Docker

The program is a single file with nothing to install beside it: the interface, SQLite and the time zones are inside.
Every release has it for Linux on amd64 and arm64.

```sh
arch=amd64   # or arm64
from=https://github.com/malik-steinert/fit-for-duty/releases/latest/download
curl -fsSL -O $from/fit-for-duty-linux-$arch.tar.gz -O $from/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS
tar -xzf fit-for-duty-linux-$arch.tar.gz && cd fit-for-duty-linux-$arch
./fit-for-duty   # http://127.0.0.1:8080
```

That is enough to try it: open the address and create the first account. The diary is the file `fit-for-duty.db` in
the folder you start it in. To keep it running, install it as a service of systemd:

<!-- tested: install -->
```sh
sudo install -m 755 fit-for-duty /usr/local/bin/
sudo install -m 600 fit-for-duty.env /etc/
sudo install -m 644 fit-for-duty.service /etc/systemd/system/
```


<!-- tested: start -->
```sh
sudo systemctl daemon-reload
sudo systemctl enable --now fit-for-duty
```

Open `http://127.0.0.1:8080` and create the first account.

- The settings are in `/etc/fit-for-duty.env` (`sudoedit /etc/fit-for-duty.env`). None of them has to be filled in.
- It listens on `127.0.0.1:8080`, which is right behind a reverse proxy on the same machine. `FFD_ADDR=:8080` in the
  settings file opens it to the network.
- The service runs as a user of its own that may write to one folder only. The diary is
  `/var/lib/fit-for-duty/fit-for-duty.db`; back it up as [Backup and restore](#backup-and-restore) says for SQLite, with
  that path. For MariaDB, MySQL or PostgreSQL, put the `FFD_DB_` settings below into the same file.
- `journalctl -u fit-for-duty` shows its log.
- To update, fetch the new archive, run the first of the three `install` lines again and
  `sudo systemctl restart fit-for-duty`. The other two lines would overwrite your settings.
- For other systems, build it from the source, see [Development](development.md). Only Linux is tested.
- When the only admin forgot the password, the program gives the account a new one while the service keeps running,
  see [A forgotten password](accounts.md#a-forgotten-password). It has to run where the diary lies and with the
  settings of the service:

<!-- tested: reset -->
```sh
sudo sh -c 'cd /var/lib/fit-for-duty && set -a && . /etc/fit-for-duty.env && exec /usr/local/bin/fit-for-duty reset-password NAME'
```

## Settings

Every setting is an environment variable, and none is required: without any, people sign in to the app itself, and
the first account is created in the browser. For Docker secrets, append `_FILE` to a name and give the path of a file that holds the value.

| Variable | Meaning | Default in the image |
|---|---|---|
| `FFD_TRUSTED_PROXIES` | optional, instead of the built-in login: networks (CIDR) of a login proxy whose `Remote-User` header is believed | – |
| `FFD_DEV_USER` | instead of any login: everyone is this user, for previews | – |
| `FFD_DB_TYPE` | `sqlite`, `mariadb`, `mysql` or `postgres` | `sqlite` |
| `FFD_DB_PATH` | file for SQLite | `/config/fit-for-duty.db` |
| `FFD_DB_HOST` | server, optionally with `:port` | – |
| `FFD_DB_NAME`, `FFD_DB_USER` | database and user | `fitforduty` |
| `FFD_DB_PASSWORD` | password for the database | – |
| `FFD_DB_TLS` | `true` for an encrypted connection with a verified certificate | `false` |
| `FFD_APP_KEY` | at least 32 characters, for example from `openssl rand -base64 32`: encrypts the API key an admin saves in the app. Keep it; without it that key has to be entered again | – |
| `FFD_AI_URL` | base URL of the AI service, for example `https://host/v1`. Like the next three, it is only a fallback once an admin has saved a service in the app | – |
| `FFD_AI_MODEL` | model name, required with the URL | – |
| `FFD_AI_KEY` | API key, if the service needs one | – |
| `FFD_AI_EXTRA` | JSON object merged into every request, for what only some services understand | – |
| `FFD_PRODUCTS_URL` | where packaged food is looked up by its barcode; `off` switches that off | `https://world.openfoodfacts.org` |
| `FFD_ADDR` | listen address | `:8080` |
| `PUID`, `PGID` | user and group that own `/config` | `1000` |
| `TZ` | time zone for the server log and for counting model usage per day | `Etc/UTC` |

Exactly one of the three sign-in methods must be set, otherwise the program refuses to start. The built-in login is the one the
compose files use; for a login proxy see [With a login proxy such as Authelia (optional)](accounts.md#with-a-login-proxy-such-as-authelia-optional). After a change in `.env` run `docker compose up -d`; a restart does not read the file again.
A new password signs out every device. Only one login attempt runs at a time and a wrong password blocks the next one for a second:
that stops guessing, but somebody who keeps trying can delay your own login. So do not expose the page to the internet without need.

Tested with SQLite, MariaDB 11.8, MySQL 8.4 and PostgreSQL 17. There is no tool to move from one database to another.

## Update

`docker compose pull && docker compose up -d`; without Docker see [above](#install-without-docker). Open pages load the new interface by themselves, see
[Open pages keep up](diary.md#open-pages-keep-up). The schema is migrated at startup. With SQLite, the app keeps a copy from before the migration as
`fit-for-duty.db.before-vN`; with a database server, make a backup first.

## Backup and restore

A backup of the database holds a saved API key only in encrypted form. That protects it as long as `FFD_APP_KEY` is
not kept in the same place; to restore on another server, bring the app key along or enter the API key again.

SQLite, safe while running (a plain `cp` is not):

```sh
sqlite3 config/fit-for-duty.db "VACUUM INTO 'backup.db'"
# restore
docker compose down && rm -f config/fit-for-duty.db-wal config/fit-for-duty.db-shm && cp backup.db config/fit-for-duty.db && docker compose up -d
```

MariaDB:

```sh
docker compose exec -T db sh -c 'mariadb-dump -u fitforduty -p"$MARIADB_PASSWORD" --single-transaction fitforduty' > backup.sql
# restore
docker compose stop fit-for-duty && docker compose exec -T db sh -c 'mariadb -u fitforduty -p"$MARIADB_PASSWORD" fitforduty' < backup.sql && docker compose start fit-for-duty
```

PostgreSQL:

```sh
docker compose exec -T db pg_dump -U fitforduty --clean --if-exists fitforduty > backup.sql
# restore
docker compose stop fit-for-duty && docker compose exec -T db psql -v ON_ERROR_STOP=1 -U fitforduty fitforduty < backup.sql && docker compose start fit-for-duty
```
