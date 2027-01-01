# Estimates by a model, and barcodes

Two optional ways to fill an entry. The app works without either. Part of the documentation of [Fit for Duty](../README.md).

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
