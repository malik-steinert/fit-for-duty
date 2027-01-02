# Access keys and the API

For Home Assistant, scripts and agents. Part of the documentation of [Fit for Duty](../README.md).

## Access keys: Home Assistant, scripts and agents

*My account → Access keys* creates keys for other programs. A key belongs to one person and opens that person's diary,
without the password and without a browser:

```sh
curl -H "Authorization: Bearer ffd_…" https://fit.example/api/days/2026-12-29
```

- A key **reads** the whole diary of its owner, as it appears in the export: food, workouts, body values, goals, the
  body settings and the unit chosen for insulin. If it was created with write access, it also **writes**: it adds, changes and deletes entries, workouts and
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
| `GET /api/measurements?kind=weight&today=…&days=30` | one value per day, the last one taken on it; for the kinds see [Body](diary.md#body) |
| `GET /api/training?today=…&days=30` | the workouts per day with their duration |
| `GET /api/progress?exercise=…&today=…&days=90` | one exercise over time with its best |
| `GET /api/workouts?today=…&q=…` | earlier workouts, searched by name |
| `GET /api/suggestions?today=…&q=…`, `GET /api/exercises?today=…&q=…` | earlier food and exercises, searched by name |
| `GET /api/export` | everything, see [export and import](accounts.md#moving-a-diary-export-and-import) |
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
