# Contributing

Thank you for wanting to improve Fit for Duty. Bug reports and ideas are welcome as issues. For anything larger than a
small fix, please open an issue before you write code, so that we agree on what it should do.

## Working on the code

- `./check.sh` is the one gate: tests of the interface, audit, build, formatting, `go vet`, the Go tests, a
  vulnerability check and the static binaries. A change is ready when it passes. Before a release it also runs
  against MariaDB, MySQL and PostgreSQL, see the README.
- Behaviour comes with a test that fails without the change.
- A change that people who run the app will notice gets a line in `CHANGELOG.md`, under a heading `## Unreleased` at
  the top. Say so there if they have to do something before they update.
- Code, comments and commit messages are in English. Texts of the interface live in `ui/src/locales`, one catalogue per
  language; a text that is missing in one of them fails the tests.
- One stylesheet, no component library, no new dependency without a reason that is worth its upkeep.
- What the app does not know stays unknown. It never turns a missing value into a zero.

## The terms of a contribution

Fit for Duty is under the GNU Affero General Public License, version 3. By sending a contribution (a pull request, a
patch, a text) you confirm that:

1. it is your own work, or you have the right to pass it on under these terms;
2. it is licensed under the GNU Affero General Public License, version 3, like the rest of the project;
3. you also give Malik Steinert, who maintains the project, a perpetual, worldwide, non-exclusive, royalty-free and
   irrevocable licence to use, change and distribute your contribution and to license it to others under other terms
   as well, including more permissive ones.

You keep the copyright in what you wrote. The third point keeps the project able to change its licence later, for
example to a more permissive one, without having to find everybody who ever sent a line.

Please confirm this in your pull request with the sentence: *I agree to the terms of a contribution in
CONTRIBUTING.md.*
