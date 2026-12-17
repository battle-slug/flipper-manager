# Working on Flipper Manager

## Before your first commit

1. Install the tools: `brew install go gitleaks node`
2. Install the page's tools: `npm ci --prefix web --ignore-scripts`
3. Switch the checks on: `go run ./cmd/gate install`
4. Commit with `TZ=UTC git commit`, so that commits don't show your time zone.

Git doesn't copy steps 2 and 3 with the repository, so repeat them in every new copy.

## What the checks refuse

| When | Refused |
|---|---|
| Before a commit | Private data or keys in any file or file name, a real name or email address as author, a local time zone, files such as `.env`, logs, keys and saved cards, and binary files outside the test data |
| Before a commit | Go code that isn't formatted, `go vet` problems, type errors in the page, failing tests, data races, and tests that run less than 98% of a Go package or of the page |
| On the commit message | Private data and keys |
| Before a push | Private data and keys in anything the repository has ever held, including older commits, branch names and tags |

Private data means names, logins, home folders, computer names, email and network addresses, serial numbers and hardware IDs. The checks ask your Mac for its own values every time, so none of them is written in the code. A refusal names the place and the kind of data, never the data itself.

The only identity allowed on a commit is a GitHub user name with GitHub's no-reply address.

To check the whole history at any time, run `go run ./cmd/gate history`.

## Tests in real browsers

`npm run test:browser --prefix web` runs the whole program with a simulated Flipper in Chromium and in WebKit, the engine of Safari. It takes about half a minute. The checks before a commit leave it out, so run it yourself after every change to the program.

Every Mac needs the browsers once: `web/node_modules/.bin/playwright install chromium webkit`

The tests are in `web/browser`. They change the simulated Flipper with the commands in `cmd/devfake/control.go`.

## Your own private words

Your Mac can't know every word that is private to you. Add others, such as the name of your Flipper, to `.git/info/private-terms`, one per line. Git never commits that file.

## Rules

- Write the test first, watch it fail, then write the code.
- Use made-up data: a Flipper called `Testname`, `example.com`, `192.0.2.1`.
- Never use `--no-verify`. If a check is wrong, fix it in `internal/gate`, with a test.
