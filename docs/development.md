# Development

Working on the code, releasing, and the look. Part of the documentation of [Fit for Duty](../README.md).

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

## Extending

To add a language, copy `ui/src/locales/en.ts` to a file named after its code, translate the texts, register it in
`ui/src/i18n.ts`, and add the code to `languages` in `internal/app/language.go` with the name a model is told to write in. The
type check refuses a file with a missing text, and the tests refuse a language the server does not know and any text
written directly into a component.

A further kind is a line in `bodyKinds` (internal/app/body.go), its name in `BodyKind` (ui/src/api.ts) and its texts in the
catalogues.

## Release

A release starts in [`CHANGELOG.md`](../CHANGELOG.md): the heading `## Unreleased` becomes `## 1.2.3 (2027-01-31)`,
and a tag without such a section publishes nothing. The release on GitHub takes its text from there.

A tag `v1.2.3` on GitHub runs the gate there against all four databases, boots the image once and publishes it as
`:1.2.3` and `:1` ([check.yml](../.github/workflows/check.yml)). It also sets the app up with Docker and installs the program as a service, each by running the lines
of [Installing and running](install.md) themselves (`dev/test-compose.sh`, `dev/test-service.sh`) on amd64 and on arm64, and attaches the
archives for the second way to a release (`deploy/archive.py`). The same by hand, on Debian or Ubuntu (amd64) without Docker or root:

```sh
dev/test-databases.sh fetch                 # once
eval "$(dev/test-databases.sh start)"       # throwaway servers on loopback
./check.sh && deploy/image.py build DIR && dev/test-image.py DIR && deploy/image.py push DIR TAG...
dev/test-databases.sh stop
```

The published image is built without Docker and is the same for the same source. The [`Dockerfile`](../Dockerfile)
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
