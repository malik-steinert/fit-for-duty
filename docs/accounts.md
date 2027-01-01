# Accounts, languages and moving a diary

Who can sign in, what each person can set, and how a diary moves between servers. Part of the documentation of [Fit for Duty](../README.md).

## Accounts

A new installation has no account. Whoever opens it first creates the first one, and that account is the admin.
After that nobody can do so again: everybody else gets an account from an admin. So open the page right after the
first start, before the address can be reached by anybody you do not know.

Everything else is in the avatar menu in the top right corner, which also shows who is signed in and which model is used for estimates, if any.

- *My account*, for everybody: a profile picture, the language, the height, a new username (the diary moves with it), a new
  password, signing out of all other devices, [access keys](api.md#access-keys-home-assistant-scripts-and-agents) for other programs, exporting your diary as one JSON file, importing such a file, and deleting your account. Changing the name, changing the password,
  creating a key and deleting the account all require the current password.
- *Manage users*, for admins: adding people, giving them a new password, making them admins, deleting them.
- *Model and costs*, for admins: the AI service and what it was asked for, see [Model and costs (admins)](estimates.md#model-and-costs-admins).

The rules behind it:

- Everybody has a diary of their own, and nobody can see anyone else's, not even admins.
- The profile picture is cropped to a square of 256 pixels in the browser and re-encoded by the server, so nothing but
  its pixels is kept. It is stored in the database, shown to its owner only, and part of the export.
- Deleting an account deletes its diary, so that the next person with that name starts empty.
- A new password signs that account out on every other device.
- The last admin cannot delete the own account: somebody has to remain who can add people.
- A forgotten password is replaced by an admin. Nobody can do that for the only admin, see
  [A forgotten password](#a-forgotten-password).
- Passwords are stored as salted PBKDF2-HMAC-SHA256 hashes with 600,000 rounds, sessions as hashes of their cookie.
- Wrong passwords are answered slowly and one at a time.

### A forgotten password

When the only admin forgot the password, whoever may run the program where the diary lies gives the account a new one:

<!-- tested: reset -->
```sh
docker compose exec fit-for-duty /fit-for-duty reset-password morgan
```

Without Docker, see [Install without Docker](install.md#install-without-docker) for the command.
It prints a new password of 20 characters, once and nowhere kept; everybody signed in to that account is
signed out. The account keeps its diary and remains admin. Behind a login proxy or in a preview there are no passwords
to reset.

### With a login proxy such as Authelia (optional)

Nothing here needs a login proxy, and the compose files do not use one. If you already run Authelia, Authentik
or the like, you can add it in one of two ways:

- **As an extra door.** Put the proxy's check in front of the page and leave everything above as it is. People pass
  the proxy first and then sign in to the app. The reverse proxy must pass cookies on to the app.
- **Instead of the built-in login.** Set `FFD_TRUSTED_PROXIES` to the address of the reverse proxy. The proxy then decides who gets in, and whoever it names in `Remote-User` gets a diary under
  that name. The app has no accounts of its own in this mode, so no admin and no password to change; picture,
  language, height and export are still there. The reverse proxy must overwrite `Remote-User` on every request, and nothing else may reach the app
  directly.

## Languages

English is the language the interface is written in, German is the second one.

- Until somebody chooses, the interface takes the first language the browser asks for that it speaks, and English if
  there is none. That also goes for the sign-in page.
- Everybody chooses under *My account*. The choice is kept on the server with the account and applies on every device;
  *Automatic* hands the decision back to the browser.
- Dates and numbers follow the region the browser names for that language: an English interface writes `28/12` for
  `en-GB` and `12/28` for `en-US`.
- Typed numbers are read by position, not by language, because the number pad of a phone types the decimal separator of the
  device: `12,5` and `12.5` are both twelve and a half. Only a single separator followed by exactly three digits can be
  read two ways; `1,234` is 1234 in English and 1.234 in German.
- Units are metric in every language. Times are shown in 24-hour format.
- What was entered is never translated, neither names of food nor exercises.

## Moving a diary: export and import

*My account → My data* exports everything one person entered as one JSON file: food, workouts, body values, goals,
the body settings (height, year of birth, sex, everyday activity), the language and the profile picture. *Import data* reads such a file back in, on this
server or another one, into the same account or a different one. That moves a diary between servers and between
databases (SQLite, MariaDB, MySQL, PostgreSQL), and it is a backup each person can make for themselves.

- The app first shows what the file holds for this diary, kind by kind, and writes nothing before you confirm.
- An import only adds. What the diary holds is neither changed nor deleted, and what it holds already is not added
  again: a record counts as the same when everything in it is the same. So a file can be imported twice, and into a
  diary that is in use. A day keeps the goal it has, and settings that are set keep their value.
- Every record is checked like one typed into the app. A file with a mistake is refused as a whole, and the app says where the
  first mistake is; a file is imported completely or not at all.
- Not part of an export: accounts and passwords, and what a model read for an estimate.
- An export states its format in `format`. A server reads its own format and older ones; a file from a newer version is
  refused with a message that says so; update the importing server first.

For the server as a whole, back up the database: see [Backup and restore](install.md#backup-and-restore).
