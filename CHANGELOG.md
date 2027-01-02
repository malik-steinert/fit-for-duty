# Changelog

What changed from one release to the next, newest first, for those who run Fit for Duty. Each release on GitHub
carries its section. A line under "Before you update" means there is something to do.

## 0.29.0 (2027-01-02)

Before you update:

- The update changes the database. With SQLite the app keeps a copy of the file from before beside it; with a
  database server, make a backup first.

New:

- For people who work out insulin for their meals: a setting in the account shows the carbohydrate units (of 10 or
  12 g) and the fat-protein units of each meal, in the day and while a food is entered. What is logged within half
  an hour counts as one meal. It is off until somebody chooses it, and the app names no dose.

Fixed:

- A day with unknown values no longer gets wider than the screen: "at least" may stand above its number.

## 0.28.1 (2027-01-01)

- The avatar menu says which version runs, as do `fit-for-duty version` and `/healthz`.
- After a sheet is closed, the keyboard is back where it was before instead of at the top of the page.
- The amount of a food has room for its digits on a narrow phone.
- On a narrow phone a long label is divided instead of pushing its field into the one beside it.

## 0.28.0 (2027-01-01)

Before you update:

- `FFD_USER`, `FFD_PASSWORD` and `FFD_PASSWORD_FILE` are gone. An account that came from them keeps its password and
  stays an admin, so remove the three settings.
- The update changes the database. With SQLite the app keeps a copy of the file from before beside it; with a
  database server, make a backup first.

New:

- The first account is created in the browser. Whoever opens a new installation first becomes its admin, and no
  setting has to be filled in before the first start.
- All accounts are alike. The first admin changes name and password in the app like everybody else, and the last
  admin cannot delete the own account.
- `fit-for-duty reset-password NAME` gives an account a new password, for the admin who forgot the only one.
- Without Docker: every release has the program for Linux on amd64 and arm64, with a service for systemd.
- The fields for a username and a new password say what is wrong with them before anything is sent.

## 0.25.4 (2027-01-01)

The first published version.
