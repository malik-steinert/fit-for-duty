# Fit for Duty

A small, self-hosted diary for food, training and the body. The web interface speaks English and German. One container; SQLite, MariaDB, MySQL or PostgreSQL.

In Starfleet, nobody gets around the annual physical. Sooner or later the ship's doctor calls you to sickbay, runs a
scanner over you and decides whether you are fit for duty. This diary is for officers who would rather turn up
prepared: knowing what they ate, how they trained and where their numbers have been heading. Bones is a doctor, not a
bookkeeper.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screens-dark.png">
  <img src="docs/screens-light.png" alt="Four views on a phone: the day with what was eaten against the goal, logging a meal, the workouts of a month, and the blood pressure of a month.">
</picture>

- Log food and drinks by hand; energy is required; amount, protein, carbohydrates, sugar, fat and caffeine are optional.
- Repeat an earlier meal or workout from a short list with a search. Changing the amount scales the values.
- Log workouts as sets: strength (weight and repetitions, or the help of an assisted machine), functional, endurance
  (time, distance, speed, level, metres climbed, heart rate, energy) and anything else such as a game session. Known
  exercises are suggested as you type, with the sets from last time, and each set shows next to its fields
  what it was in the previous workout.
- Log a visit to the gym exercise by exercise: what is logged within three hours of the start joins the workout that
  is in progress, unless you say otherwise. Workouts that were logged apart can be joined afterwards.
- Log values of the body: weight, waist, blood pressure, resting pulse, temperature and body fat; the height is set
  once in the account. The history shows one of them at a time over the same periods, with how it changed or what it
  was on average, and the BMI and the ratio of waist to height as plain numbers where the height is known.
- Log packaged food by a photo of its barcode, with the values from Open Food Facts.
- Let other programs read the diary or write into it with an access key: Home Assistant, a script, an agent.
- See the day against its goal, and 7, 30 or 90 days in the history: energy, body weight, and the progress of each
  exercise with its best so far.
- See the energy burned that day next to what was eaten, and the deficit or surplus between the two. The energy burned is estimated from
  weight, age and sex plus the workouts. For a workout, the app uses what a watch said for the whole session, otherwise what
  its sets say; what no set says is estimated from the duration of the workout and the body weight. Estimates are shown
  as "about".

**Unknown is not zero.** A missing nutrient stays unknown and the sum is shown as "at least". Days without entries do not
count as zero, and averages leave out the current day because it is still running. A goal applies from its start day, so
earlier days keep the goal they had.

## Estimates by a model

Optional and off by default. An admin enters the service in the app (*Model and costs*, see below), or it comes from the
environment (`FFD_AI_*`). It works with any service that has an OpenAI-compatible `/chat/completions` endpoint, cloud or
local. No provider is built in. With a service, an entry can be made in three ways: photo with an optional description,
description only, or typing the values. Without one, only typing is left, and nothing in the interface mentions a model
except the entry in the menu of an admin.

- With a photo and a description ("cup of coffee"), the description decides what it is, the photo how much.
- The model writes names and notes in the language the person uses the interface in.
- Up to six photos can show the same meal, for example the bowl plus the packages with their nutrition labels. The labels
  then give the values, the photo of the food the amount.
- A known total weight wins over the weight the model guesses.
- A workout is read the same way: from photos (the summary screen of a cardio machine, a watch, a training plan), from a
  description ("3 sets of bench press at 60 kg, 10 each, then 20 min cross trainer"), or both. The model is told to
  copy what is stated and to leave everything else unknown.
- The model only proposes. Nothing is stored before it is confirmed; the proposal is kept next to the confirmed values so
  that its errors can be measured.
- Photos are shrunk in the browser, re-encoded on the server (this drops location and camera data), sent to the configured
  address and never written to disk. What the service keeps is up to its own terms.
- *Take a photo* hands over to the camera of the system. A page cannot ask for that permission: where the browser app
  may not use the camera (on an iPhone: Settings → Apps → the browser → Camera), the picture stays black. The app says
  so when the camera comes back without a photo; *Gallery* works without the permission.
- An API key saved in the app is encrypted with `FFD_APP_KEY` before it reaches the database, and no browser is ever
  sent it again. One from the environment stays there.

### Model and costs (admins)

In the avatar menu, for admins (only with the built-in login):

- **Model.** Address, model name and API key of the service, changed without a restart and effective immediately for
  everybody. What is saved here takes precedence over `FFD_AI_*`; *Remove* returns control to the environment, or switches
  estimates off where it names no service. A key that is not typed again stays, but only for the address it was saved
  for: if the address changes, the key has to be entered again. Keeping a key needs `FFD_APP_KEY`; if the app key changes, a stored key
  can no longer be read and has to be entered again.
- **Test connection** asks the service for its list of models (`GET …/models`). That costs nothing, proves address and
  key, says whether the model is listed, and enters its prices where the list names them: per token as OpenRouter
  publishes them, or per million tokens where the list says so in its unit (it is also asked with `?detailed=true`).
- **Usage.** Requests, tokens and cost for 7, 30 or 90 days, in total, by model and by person. The cost of a request is
  fixed when it is made: what the service says it charged (`usage.cost`, or a receipt in US dollars that
  some services add as `x_<service>_pricing`), otherwise tokens times the prices entered, otherwise unknown. Requests without a known cost are counted separately, and the sum
  then reads "at least". Amounts are in US dollars.
- **What is kept:** one row per day, person and model with these numbers, and nothing of what was asked or answered.
  Days follow the time zone of the server (`TZ`). When a username changes, its numbers move with it; when an account is deleted, they stay
  without a name, so that the sum stays true. When a login proxy replaces the built-in login, there is no admin, so nothing is counted and
  `FFD_AI_*` is the only way.

Planned: reports. The app does the arithmetic, a model may only put it into words.

## Packaged food by its barcode

On by default, and it needs no model. In the entry sheet, *Barcode* accepts a photo of the barcode on a package, or the
number printed below it, and fills the entry with what [Open Food Facts](https://world.openfoodfacts.org) knows about
the product: name, and energy, protein, carbohydrates, sugar, fat and caffeine per 100 g or ml. One tap sets the amount
to a serving, the whole package or 100; any other amount scales the values. Nothing is saved before you confirm.

- The photo is read on your server and kept nowhere. It reads EAN-13, EAN-8 and UPC-A, in any direction, from a photo
  taken reasonably close and sharp; where it cannot, the app says so and the number can be typed. Typed numbers are
  checked by their last digit before anything is asked.
- Only the number of the barcode leaves the server, in a request from the server itself: Open Food Facts sees neither
  the person nor the device. Nothing else about the diary is sent.
- The data there is entered by volunteers (licence: ODbL). It can be wrong or missing, so the app asks you to compare it with
  the package. What the database does not know stays unknown, and values no food can have are dropped.
- `FFD_PRODUCTS_URL=off` switches the lookup off; the barcode then appears nowhere in the interface. The variable can
  also name another server that answers like Open Food Facts, for example a mirror of your own.

## Install with Docker

You need [`docker-compose.yml`](docker-compose.yml) and [`.env.example`](.env.example):

```sh
mkdir fit-for-duty && cd fit-for-duty
files=https://raw.githubusercontent.com/malik-steinert/fit-for-duty/main
curl -fsSLo docker-compose.yml $files/docker-compose.yml
curl -fsSLo .env $files/.env.example && chmod 600 .env   # set FFD_USER and FFD_PASSWORD
docker compose up -d                                     # http://localhost:8080
```

That is the default with SQLite. For another database, take one of these as your `docker-compose.yml` instead:

| File | Database | When |
|---|---|---|
| [`docker-compose.yml`](docker-compose.yml) | SQLite, one file in `./config` | the default, enough for a household |
| [`compose/mariadb.yaml`](compose/mariadb.yaml) | MariaDB | you prefer or already run MariaDB |
| [`compose/postgres.yaml`](compose/postgres.yaml) | PostgreSQL | you prefer or already run PostgreSQL |

To build the image yourself instead of pulling it, clone the repository and run `docker build -t fit-for-duty .`, or
remove the `#` in front of `build: .` in `docker-compose.yml`.

The image runs on amd64 and arm64. It starts as root only to hand `/config` to `PUID:PGID` and then continues as that user. If you
set `user:` instead, it never is root and also works with `cap_drop: [ALL]` and `read_only: true`; the folder must then
already belong to that user.

Put it behind HTTPS before you open it to more than your own network. The reverse proxy should send `X-Forwarded-Proto`, so that
the login cookie is only sent over HTTPS.

## Accounts

With the built-in login, the account named in `FFD_USER` is the first admin. Its name and password stay in the
configuration and are changed there, which is also the way back in if the password is forgotten. Everything else is
in the avatar menu in the top right corner, which also shows who is signed in and which model is used for estimates, if any.

- *My account*, for everybody: a profile picture, the language, the height, a new username (the diary moves with it), a new
  password, signing out of all other devices, [access keys](#access-keys-home-assistant-scripts-and-agents) for other programs, exporting your diary as one JSON file, importing such a file, and deleting your account. Changing the name, changing the password,
  creating a key and deleting the account all require the current password.
- *Manage users*, for admins: adding people, giving them a new password, making them admins, deleting them.
- *Model and costs*, for admins: the AI service and what it was asked for, see [above](#model-and-costs-admins).

The rules behind it:

- Everybody has a diary of their own, and nobody can see anyone else's, not even admins.
- The profile picture is cropped to a square of 256 pixels in the browser and re-encoded by the server, so nothing but
  its pixels is kept. It is stored in the database, shown to its owner only, and part of the export.
- Deleting an account deletes its diary, so that the next person with that name starts empty.
- A new password signs that account out on every other device.
- If the configuration names somebody else later, the former account keeps its diary but is locked until an admin gives
  it a password.
- Passwords are stored as salted PBKDF2-HMAC-SHA256 hashes with 600,000 rounds, sessions as hashes of their cookie.
- Wrong passwords are answered slowly and one at a time.

### With a login proxy such as Authelia (optional)

Nothing here needs a login proxy, and the compose files do not use one. If you already run Authelia, Authentik
or the like, you can add it in one of two ways:

- **As an extra door.** Put the proxy's check in front of the page and leave everything above as it is. People pass
  the proxy first and then sign in to the app. The reverse proxy must pass cookies on to the app.
- **Instead of the built-in login.** Set `FFD_TRUSTED_PROXIES` to the address of the reverse proxy and remove `FFD_USER`
  and `FFD_PASSWORD`. The proxy then decides who gets in, and whoever it names in `Remote-User` gets a diary under
  that name. The app has no accounts of its own in this mode, so no admin and no password to change; picture,
  language, height and export are still there. The reverse proxy must overwrite `Remote-User` on every request, and nothing else may reach the app
  directly.

## Access keys: Home Assistant, scripts and agents

*My account → Access keys* creates keys for other programs. A key belongs to one person and opens that person's diary,
without the password and without a browser:

```sh
curl -H "Authorization: Bearer ffd_…" https://fit.example/api/days/2026-12-29
```

- A key **reads** the whole diary of its owner, as it appears in the export: food, workouts, body values, goals, and the
  body settings. If it was created with write access, it also **writes**: it adds, changes and deletes entries, workouts and
  measurements and sets goals.
- A key changes nothing else and reaches nothing else: not the account or its password, not the settings or the
  profile picture, not other keys, not the model, the barcode lookup or the import, and nothing an admin does. Routes
  are opened to keys one by one; a new route stays closed to keys until it is opened explicitly.
- The key is shown once, when it is created. The database keeps only a hash of it and the day it was last used.
- A key stays valid until it is deleted, even after a password change, so that changing the password does not break what runs
  unattended. Deleting the account deletes its keys, and the keys of an account that cannot sign in do not work.
- Creating a key asks for the current password: a key outlasts a session, so a session alone must not be enough.
- Up to 20 keys per person. Give each program its own, so that one can be deleted without the others.

What a key can ask for. Days are `YYYY-MM-DD`, times `HH:MM`. Every request that looks back must give the day to count back from in
`today`, because the server does not know the caller's time zone; where it covers a period, `days` says how long,
1 to 366.

| Request | Answer |
|---|---|
| `GET /api/session` | whose diary it is, under `key` the name of the key and whether it may write, under `body_kinds` what can be measured |
| `GET /api/days/{day}` | one day: entries, workouts, measurements, the goal, the sum, and the energy burned that day |
| `GET /api/history?today=…&days=7` | sums, goal and energy burned per day |
| `GET /api/measurements?kind=weight&today=…&days=30` | one value per day, the last one taken on it; for the kinds see [Body](#body) |
| `GET /api/training?today=…&days=30` | the workouts per day with their duration |
| `GET /api/progress?exercise=…&today=…&days=90` | one exercise over time with its best |
| `GET /api/workouts?today=…&q=…` | earlier workouts, searched by name |
| `GET /api/suggestions?today=…&q=…`, `GET /api/exercises?today=…&q=…` | earlier food and exercises, searched by name |
| `GET /api/export` | everything, see [export and import](#moving-a-diary-export-and-import) |
| `POST /api/entries`, `PUT`/`DELETE /api/entries/{id}` | food and drink |
| `POST /api/workouts`, `PUT`/`DELETE /api/workouts/{id}`, `POST /api/workouts/{id}/sets` | workouts and their sets |
| `POST /api/measurements`, `PUT`/`DELETE /api/measurements/{id}` | body values |
| `PUT /api/goals/{day}` | the goal that applies from that day |

Records are JSON and look as they do in the export. Every quantity is kept as fine as it is usually given, and a
finer number is rounded: nutrients, amounts and energy to a tenth; a weight lifted and a speed to a hundredth; a
distance to the metre; ascent and heart rate whole; body values as `body_kinds` in `GET /api/session` says
(`decimals`). A form shows a stored number in full, so opening a record in the app and saving it untouched changes
nothing. Only a few fields are required:

```sh
KEY="Authorization: Bearer ffd_…"; JSON="Content-Type: application/json"
curl -H "$KEY" -H "$JSON" -d '{"day":"2026-12-29","time":"12:30","name":"Lentil soup","kcal":340}' https://fit.example/api/entries
curl -H "$KEY" -H "$JSON" -d '{"day":"2026-12-29","time":"07:05","kind":"weight","value":79.6}' https://fit.example/api/measurements
curl -H "$KEY" -H "$JSON" -d '{"day":"2026-12-29","time":"18:00","name":"Run","sets":[{"exercise":"Running","kind":"cardio","duration":1800,"distance":5000}]}' https://fit.example/api/workouts
```

Amounts are grams or millilitres, energy kcal, nutrients grams, caffeine milligrams; in a set, weight is kilograms,
duration seconds, distance and ascent metres, speed km/h. A value that is left out is unknown, not zero. Answers:
`401` with `{"code":"key_invalid"}` for a key that is unknown or deleted, `403` with `key_read_only` or
`key_forbidden` for what the key may not do, `400` with `{"error":"…"}` for a record that is not accepted.

For Home Assistant, a sketch based on its documentation of the RESTful integrations. We have not tested it there:

```yaml
# secrets.yaml
fit_for_duty_key: "Bearer ffd_…"

# configuration.yaml
rest:
  - resource_template: "https://fit.example/api/days/{{ now().strftime('%Y-%m-%d') }}"
    headers:
      Authorization: !secret fit_for_duty_key
    scan_interval: 300
    sensor:
      - name: "Energy eaten today"
        value_template: "{{ value_json.total.kcal | round(0) }}"
        unit_of_measurement: "kcal"

rest_command:
  fit_for_duty_weight: # call with data: {weight: 79.6}; needs a key that may write
    url: "https://fit.example/api/measurements"
    method: post
    headers:
      Authorization: !secret fit_for_duty_key
    content_type: "application/json"
    payload: '{"day":"{{ now().strftime("%Y-%m-%d") }}","time":"{{ now().strftime("%H:%M") }}","kind":"weight","value":{{ weight }}}'
```

Behind a login proxy that is used *instead of* the built-in login, a program has no way to sign in at the proxy. The proxy
then has to let requests to `/api/` with an `Authorization` header pass without its login, and must still remove any
`Remote-User` a client sends. The key alone then says whose diary it is, and creating a key asks for no password,
because the app has none.

## Repeating

Meals and workouts are repeated in the same way, and from one place only: the button *Repeat an earlier meal* or *Repeat an earlier
workout* in the sheet for a new entry opens a card of its own with a search field and a short list. Choosing one fills
the sheet, to be changed and saved. The list does not grow with the diary:

- It shows a dozen at most (ten workouts), the ones logged last first, up to the day the entry is for.
- A name that was used several times stands for its latest entry, so a workout done every Monday is one line.
- Everything else is found by typing: a part of the name, for workouts also of an exercise, through the whole diary.

## Workouts

A workout is one visit: a title, a time, and sets in the order they were done. The form shows each exercise once with
all its sets, even where they alternate with another exercise in a superset; saving keeps the order.

- **Adding to a workout in progress.** While logging for today, *Belongs to* names the latest workout that began within the
  last three hours. The new sets are appended to it; its title, time and energy stay. Choose *New workout* for a
  second one on the same day.
- **Repeating.** A new workout can start from an earlier one: *Repeat an earlier workout* copies the title, exercises
  and sets as they were, to be changed where today differs. Energy and heart rate are left out, because they were measured on that earlier
  day. There are no separate templates to keep up to date: next week starts from this week.
- **Joining afterwards.** Open a workout, choose another one of the same day under *Belongs to* and save. The sets are
  put in chronological order, and the joined workout begins when the earlier one began. This cannot be undone.
- **Assisted machines.** For assisted pull-ups or dips, *+ Assist* adds the counterweight as a field of its own. It is
  not weight moved: more of it means less work, so it is kept apart from the weight.
- **History.** *History → Workout* first shows the workouts themselves: how many in 7, 30 or 90 days, on how many
  days, how long in all, and the same count for the period before. A bar per day is the time between start and end; a
  workout without an end counts as a workout but has no time, and gets a short mark instead of a bar. The chosen day lists its
  workouts with time, exercises, sets and what they burned.
- **Progress.** Below that, one exercise over time: the best of each day as a curve, the latest day and
  the best so far. What counts is chosen from what was logged for the exercise: the heaviest set, for assisted
  machines the least assist, otherwise the total distance or duration that day, otherwise the most repetitions in one set. With the
  same weight, the day with more repetitions is the better one. No one-rep maximum is calculated: it would be a second estimate.
- **Energy.** If a watch measured the whole workout, that figure is used. Otherwise each set counts with its own value,
  which usually only cardio machines give, and the rest is estimated by the app, not by a model, as
  MET × body weight × hours:
  - a set with a duration from that duration;
  - sets without one, as in strength training, from the time between *Start* and *End* that no set accounts for;
  - with 3.5 MET for strength, 3.8 for functional, 5.0 for cardio and 4.0 for anything else, taken from the
    [2024 Adult Compendium of Physical Activities](https://pacompendium.com/conditioning-exercise/) for moderate effort;
  - with the last body weight up to that day, or, for workouts before any weight was logged, the first weight ever logged.

  The result includes what the body burns at rest in that time, as the displays of machines do, and it is rough: the
  app knows the kind of a set, not how hard it was. It is shown as "about". Without a body weight, or without an end
  for the sets that have no duration, that part is left out, and the day shows "at least" and says which of the two is
  missing. The end is set while logging: adding an exercise to a workout of today moves it to now, and *End: Now* does
  the same for a workout that was entered as a whole.
- **Notes.** A model is asked to put a remark that holds for every set of an exercise on the first set only.

## Body

*Log → Body* first asks which value, then for the value, with day and time. The form remembers the kind that was
logged last.

| Kind | In requests | Unit | Accepted | Kept to |
|---|---|---|---|---|
| Weight | `weight` | kg | 20 to 500 | 0.01 |
| Waist | `waist` | cm | 30 to 300 | 0.1 |
| Blood pressure | `blood_pressure` | mmHg | upper 50 to 300, lower 20 to 200 and below the upper one | 1 |
| Resting pulse | `resting_pulse` | beats per minute | 20 to 250 | 1 |
| Temperature | `temperature` | °C | 30 to 45 | 0.01 |
| Body fat | `body_fat` | % | 1 to 75 | 0.1 |

A blood pressure is one measurement of two values: `value` is the upper one, `lower` the lower one, and neither is
saved without the other. Several measurements on one day are fine, and the history counts the last one of each day.
Days without a measurement stay empty; nothing is filled in between. For weight, waist, temperature and body fat the
history says how the value changed, the last measured day minus the first one of the period; for blood pressure and
resting pulse it says the mean of the measured days. Each chart shows at least a span that fits its kind (2 kg, 20
mmHg), so that the usual ups and downs of a week do not look like a fall. The day view shows the weight in large type
and lists everything else that was measured below it.

The height is set once under *My account*, in centimetres. With it, the BMI stands next to each weight and the ratio
of waist to height next to each waist, as numbers without any judgement of them. None of this is ever sent to a
model, and the app reads no meaning into a value: it is a diary, not a medical device.

A further kind is a line in `bodyKinds` (internal/app/body.go), its name in `BodyKind` (ui/src/api.ts) and its texts in the
catalogues.

### Energy burned in a day

With a weight, the year of birth and the sex, the app estimates the energy burned that day and shows the deficit or surplus
against what was eaten:

- **At rest:** the formula the German Nutrition Society (DGE) gives in its
  [questions and answers on energy intake](https://www.dge.de/gesunde-ernaehrung/faq/energiezufuhr/) (question 6):
  (0.047 × kg − 0.01452 × age + 3.21) × 239 kcal a day, with 1.009 added inside the brackets for men. The weight is
  the one of that time, as for workouts. It is a formula for adults.
- **Everyday life:** times the level of activity from the same source (question 9): 1.4 mostly sitting, 1.6 sitting with
  some standing or walking, 1.8 mostly standing or walking, 2.0 physically hard work. These are the lower ends of the
  ranges, because sport is not part of them here. If no level has been chosen, 1.4 is used.
- **Workouts:** added with what they burned. That figure includes what the body burns anyway during the workout, so the
  time between its start and end is taken out of everyday life instead of being counted twice.

A day without logged food has no balance, and a day with a workout that could not be estimated in full shows "at
least". Without one of the three values there is no estimate; the day then says what is missing.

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

To add a language, copy `ui/src/locales/en.ts` to a file named after its code, translate the texts, register it in
`ui/src/i18n.ts`, and add the code to `languages` in `internal/app/language.go` with the name a model is told to write in. The
type check refuses a file with a missing text, and the tests refuse a language the server does not know and any text
written directly into a component.

## Install as an app

The page is a web app that can be installed: in Chrome or Edge with *Install app* / *Add to Home screen*, in
Safari with *Share → Add to Home Screen*. It then opens without the browser's bars, has its own icon, and a long press
on the icon offers *Log food*, *Log workout* and *Log weight*. Browsers only offer this over HTTPS (or on localhost). These three names
and the description come from a file the browser reads before anybody is signed in, so they are English for everybody.

It stays an online app: there is no offline mode, because a diary that silently keeps entries on one phone would not be
a diary one can trust. The icon is drawn by `dev/icons.py`.

## Open pages keep up

A page that is open follows its diary. What you log on the phone appears on the tablet at once, and so does what a
script or Home Assistant sends with an access key. Nothing you are typing is touched: the view behind an open sheet
loads again, the sheet stays as it is.

The same connection tells an open page when the server has been updated. The page then loads itself again, so nobody
goes on working with the interface of the version before. It does that in place and only when nobody is in the
middle of something: no sheet or menu is open, nothing is being typed, no notice is showing and the page has not
been touched for five seconds. The new page opens at the same day, the same range of the history and the same place
on the page. The app never goes anywhere by itself.

Each open page keeps one request open for this (`GET /api/events`, server-sent events), and all the server says on it
is that something changed; the page then asks for what it shows the usual way. A page in the background closes the
request and catches up when it is back. An open page costs the server about a quarter of a megabyte of memory and,
every 25 seconds, one line and one look whether its sign-in still holds.

- **Behind a reverse proxy** the answer has to be passed on as it comes instead of being collected. Caddy and Traefik
  do that by themselves. For nginx the app sends `X-Accel-Buffering: no`; its `proxy_read_timeout` must stay above 25
  seconds, which the default does.
- **Without a reverse proxy**, over plain HTTP/1.1, a browser opens at most six connections to one host, and every
  visible tab of the diary holds one of them.
- **If the request cannot stay open**, the app works as it did without: a page loads again when it comes back to the
  front, and learns of an update with its next request.
- Only the pages of the same person are told, an access key cannot listen, and one person can have twelve pages open.
- Only what goes through the app is noticed. Several containers on one database would each tell only their own pages.

## Settings

Every setting is an environment variable. For Docker secrets, append `_FILE` to a name and give the path of a file that holds the value.

| Variable | Meaning | Default in the image |
|---|---|---|
| `FFD_USER`, `FFD_PASSWORD` | built-in login: the first admin, who adds everybody else in the app | – |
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
compose files use; for a login proxy see [above](#with-a-login-proxy-such-as-authelia-optional). After a change in `.env` run `docker compose up -d`; a restart does not read the file again.
A new password signs out every device. Only one login attempt runs at a time and a wrong password blocks the next one for a second:
that stops guessing, but somebody who keeps trying can delay your own login. So do not expose the page to the internet without need.

Tested with SQLite, MariaDB 11.8, MySQL 8.4 and PostgreSQL 17. There is no tool to move from one database to another.

## Update

`docker compose pull && docker compose up -d`. Open pages load the new interface by themselves, see
[Open pages keep up](#open-pages-keep-up). The schema is migrated at startup. With SQLite, the app keeps a copy from before the migration as
`fit-for-duty.db.before-vN`; with a database server, make a backup first.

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

For the server as a whole, back up the database:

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

## Release

A tag `v1.2.3` on GitHub runs the gate there against all four databases, boots the image once and publishes it as
`:1.2.3` and `:1` ([check.yml](.github/workflows/check.yml)). The same by hand, on Debian or Ubuntu (amd64) without Docker or root:

```sh
dev/test-databases.sh fetch                 # once
eval "$(dev/test-databases.sh start)"       # throwaway servers on loopback
./check.sh && deploy/image.py build DIR && dev/test-image.py DIR && deploy/image.py push DIR TAG...
dev/test-databases.sh stop
```

The published image is built without Docker and is the same for the same source. The [`Dockerfile`](Dockerfile)
builds an image with the same content for those who build with Docker; a test keeps the two alike. The published one goes to `ghcr.io/malik-steinert/fit-for-duty`;
`REGISTRY_IMAGE` names another place, `REGISTRY_USER` and `REGISTRY_TOKEN` sign in there. `LICENSE` and
`THIRD_PARTY_LICENSES.md` are packed into it under `/licenses`; `dev/licenses.py` writes the second one anew when a
dependency changes, and the gate fails until that has been done.

## Look

One stylesheet, `ui/src/style.css`, no component library. Every view is made of the same few pieces: cards on a tinted
ground, a label with a short rounded bar in front of each card, a switch for "one of a few", fields in wells. Three
colours name the three areas wherever they show up: blue-green for food and energy, amber for workouts, violet for the
body. Gold marks what goes over a goal, red is for errors only. Colours are defined once as light/dark pairs at the top
of the stylesheet.

## Develop

Go 1.27 and Node 22.18 or newer (its test runner reads TypeScript directly). The server is one Go package, `internal/app`, with
`main.go` in front of it; the interface is in `ui/` and is built into `internal/app/dist`, which the binary embeds. `cd ui && npm run dev` proxies `/api` to a server on port 8080.

Beside tests with examples there are rules that must hold for every input, such as "opening a record and saving it
untouched changes nothing": `ui/src/properties.test.ts` (fast-check looks for an input that breaks one) and
`TestSavingWhatWasSavedChangesNothing` in `internal/app` on the server (`testing/quick`). Both run with the other tests.

```sh
./check.sh                                                 # tests, audit and build
FFD_DEV_USER=demo FFD_DB_PATH=demo.db ./fit-for-duty    # preview without login
./demo.py http://127.0.0.1:8080                            # invented meals, workouts and body values
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for how to work on the code and under which terms contributions are taken,
and [SECURITY.md](SECURITY.md) for reporting a vulnerability.

## Licence

Fit for Duty is free software under the [GNU Affero General Public License, version 3](LICENSE). You may run, study,
change and pass it on. If you pass it on, or let others use a changed version over a network, they get the source of
that version under the same licence; the avatar menu links to the source for that purpose, and a fork
puts its own address there (`sourceURL` in internal/app/app.go).

The licence covers the code. It gives no right to the name "Fit for Duty" or to the icon as a trademark (section 7e of the
licence): a fork that is passed on or offered as a service takes a name and an icon of its own.

The name is a fan's nod to Star Trek. This project is not affiliated with, endorsed by or connected to the owners of
that franchise.

The third-party components in the binary and the image, and their licences, are listed in
[THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

Copyright © 2026 Malik Steinert
