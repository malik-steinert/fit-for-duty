# Fit for Duty

A self-hosted diary for what you eat, how you train and what your body measures. It runs as one container, keeps
everything in your own database, and speaks English and German.

**Bring your own LLM.** Point it at any OpenAI-compatible service, in the cloud or on your own hardware, and log a
meal from a photo. No provider is built in and none is needed: without a model, everything still works by hand.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screens-dark.png">
  <img src="docs/screens-light.png" alt="Four views on a phone: the day with what was eaten against the goal, logging a meal, the workouts of a month, and the blood pressure of a month.">
</picture>

In Starfleet, nobody gets around the annual physical. Sooner or later the ship's doctor calls you to sickbay, runs a
scanner over you and decides whether you are fit for duty. This diary is for officers who would rather turn up
prepared: knowing what they ate, how they trained and where their numbers have been heading. Bones is a doctor, not a
bookkeeper.

## Features

- **Bring your own LLM.** Estimate a meal or a workout from photos, a description or both, with the service and
  model you choose. It only proposes; you confirm. Admins see what each model and person cost.
- **Food and drink.** Log by hand, by the barcode on a package, or by repeating an earlier meal. Only the energy is
  required; protein, carbohydrates, sugar, fat and caffeine are optional.
- **Workouts.** Sets for strength, cardio, functional training and anything else. Log a gym visit exercise by
  exercise and see what you did last time next to each field.
- **For people on insulin.** Switched on in the account, each meal shows its carbohydrate units and its fat-protein
  units, in the day and while you enter a food. The app names no dose.
- **Body.** Weight, waist, blood pressure, resting pulse, temperature and body fat.
- **The day and the history.** What you ate against your goal, what you burned, and the difference. 7, 30 or 90
  days of energy, body values, workouts and the progress of each exercise.
- **A diary for each person.** Several accounts in one installation. Nobody sees another person's diary, not even an
  admin.
- **Access keys.** Home Assistant, scripts and agents read the diary or write into it over a plain HTTP API.
- **An app on your phone.** Installable from the browser. Open pages follow the diary as it changes.
- **Yours to move.** SQLite, MariaDB, MySQL or PostgreSQL; amd64 and arm64; export and import as one JSON file.

## Setup

You need Docker with Compose.

```sh
mkdir fit-for-duty && cd fit-for-duty
files=https://raw.githubusercontent.com/malik-steinert/fit-for-duty/main
curl -fsSLo docker-compose.yml $files/docker-compose.yml
curl -fsSLo .env $files/.env.example && chmod 600 .env   # optional settings, nothing to fill in
docker compose up -d                                     # http://localhost:8080
```

Open the address and create the first account: it is the admin and adds everybody else under *Manage users*.
Do that right away, because whoever opens a new installation first gets to create it. Put the app behind HTTPS
before you open it to more than your own network.

No Docker? The program is a single file without dependencies:
[Install without Docker](docs/install.md#install-without-docker).

Other databases, every setting, updates and backups: [Installing and running](docs/install.md).

## Good to know

- **Unknown is not zero.** A nutrient you leave out stays unknown, and the sum then reads "at least". Days without
  entries do not count as zero.
- **It works without AI.** Everything can be typed. A model only proposes, and nothing is saved before you confirm.
- **Photos are not kept.** A photo for an estimate is sent to the service you configured and never written to disk.
  A barcode is read on your server; only its number goes to Open Food Facts.
- **Estimates say so.** Energy burned is calculated from weight, age, sex and your workouts, and shown as "about".
- **A diary, not a coach.** No judgement of your values, no streaks, no badges, no community.
- **Online only.** There is no offline mode: entries kept silently on one phone would make a diary you cannot trust.
- **Metric units, adults.** Kilograms, kilometres and kcal in every language; the formulas are those for adults.

## Documentation

| | |
|---|---|
| [Installing and running](docs/install.md) | with or without Docker, databases, settings, updates, backups |
| [Accounts, languages and moving a diary](docs/accounts.md) | sign-in, login proxy, export and import |
| [How the diary works](docs/diary.md) | what can be logged and how the app counts |
| [Estimates by a model, and barcodes](docs/estimates.md) | bring your own LLM, its costs, Open Food Facts |
| [Access keys and the API](docs/api.md) | Home Assistant, scripts, agents |
| [Development](docs/development.md) | building, testing, releasing |
| [Changelog](CHANGELOG.md) | what changed from one release to the next, and what to do before an update |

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
