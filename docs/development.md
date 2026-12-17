# Working on Flipper Manager

## Before your first commit

1. Install the tools: `brew install go gitleaks`
2. Switch the checks on: `go run ./cmd/gate install`
3. Commit with `TZ=UTC git commit`, so that commits don't show your time zone.

Git doesn't copy step 2 with the repository, so repeat it in every new copy.

## What the checks refuse

| When | Refused |
|---|---|
| Before a commit | Private data or keys in any file or file name, a real name or email address as author, a local time zone, files such as `.env`, logs, keys and saved cards, and binary files outside the test data |
| Before a commit | Code that isn't formatted, `go vet` problems, failing tests, data races, and packages whose tests run less than 98% of their code |
| On the commit message | Private data and keys |
| Before a push | Private data and keys in anything the repository has ever held, including older commits, branch names and tags |

Private data means names, logins, home folders, computer names, email and network addresses, serial numbers and hardware IDs. The checks ask your Mac for its own values every time, so none of them is written in the code. A refusal names the place and the kind of data, never the data itself.

The only identity allowed on a commit is a GitHub user name with GitHub's no-reply address.

To check the whole history at any time, run `go run ./cmd/gate history`.

## Your own private words

Your Mac can't know every word that is private to you. Add others, such as the name of your Flipper, to `.git/info/private-terms`, one per line. Git never commits that file.

## Rules

- Write the test first, watch it fail, then write the code.
- Use made-up data: a Flipper called `Testname`, `example.com`, `192.0.2.1`.
- Never use `--no-verify`. If a check is wrong, fix it in `internal/gate`, with a test.
