# Working on Flipper Manager

## Before your first commit

1. Install the tools: `brew install go gitleaks node`
2. Install the page's tools: `npm ci --prefix web --ignore-scripts`
3. Switch the checks on: `go run ./cmd/gate install`
4. Add [your own private words](#your-own-private-words) to the list that step 3 names.
5. Commit with `TZ=UTC git commit`, so that commits don't show your time zone.

Git doesn't copy steps 2 to 4 with the repository, so repeat them in every new copy. Repeat step 3 after every change in `internal/gate`, on a branch that has it. `go test -count=1 -run ChecksAreOn ./internal/gate` fails while the checks are off.

Step 3 puts the hooks and a copy of the program into Git's own folder for hooks in `.git`, so that they also run in a second work folder, on a branch without code and after the folder is moved. It switches signing off for this repository, because a signature shows whose key made it.

## What is checked when

| When | Refused |
|---|---|
| Before a commit | Private data or keys in any file or file name, another identity than the one below, a local time zone, files such as `.env`, logs, keys and saved cards, and binary files other than recordings in the test data and [plain pictures](#pictures) |
| Before a commit | Go code that isn't formatted, `go vet` problems, type errors in the page, failing tests, data races, and tests that run less than 98% of a Go package or of the page |
| On the commit message | Private data and keys |
| Before a push | Private data, keys and other identities in everything that the push sends, including older commits, messages, and the names of branches and tags |

The check before a commit reads exactly what is staged. Git doesn't run it for `git merge` and `git pull` without conflicts, `git rebase`, `git cherry-pick`, `git revert`, `git am`, `git tag` and `git stash`. What these make is checked only at the push, and a stash never leaves your Mac.

Private data means names, logins, home folders, computer names, time zones, email and network addresses, serial numbers and hardware IDs. The checks ask your Mac for its own values every time, so none of them is written in the code. A refusal names the place and the kind of data, never the data itself.

The only identity allowed is the GitHub user name that made the first commit, with GitHub's no-reply address. Merge pull requests on your Mac and push the result: GitHub's merge button signs its commits and gives them your browser's time zone.

To check everything that the repository has ever held, run `go run ./cmd/gate history`.

## Tests in real browsers

`npm run test:browser --prefix web` runs the whole program with a simulated Flipper in Chromium and in WebKit, the engine of Safari. It takes about half a minute. The checks before a commit leave it out, so run it yourself after every change to the program.

Every Mac needs the browsers once: `web/node_modules/.bin/playwright install chromium webkit`

The tests are in `web/browser`. They change the simulated Flipper with the commands in `cmd/devfake/control.go`.

## Your own private words

Your Mac can't know every word that is private to you. Add the others to `.git/info/private-terms`, one per line, and remarks on lines of their own that start with `#`. Git never commits that file. These belong there:

- the name of your Flipper, if it isn't always connected
- first names, also those of your family and friends
- phone numbers and postal addresses
- the names of your Wi-Fi networks
- every word with an accent, in both written forms

A Mac can store `é` as one letter, or as `e` and an accent. Both look the same. This adds the second form of every word on the list:

```sh
more=$(iconv -f UTF-8 -t UTF-8-MAC .git/info/private-terms) && { echo; echo "$more"; } >> .git/info/private-terms
```

## Made-up examples that are accepted

| Kind | Accepted |
|---|---|
| Flipper | the name `Testname`, a hardware ID or Bluetooth address of zeros |
| Home folder | `/Users/you`, `/home/you`, `C:\Users\you`, `/Users/Shared` |
| Email address | any name at `example.com`, `example.net` or `example.org`, or at a server ending in `.example`, `.invalid` or `.test` |
| Network address | `127.0.0.1`, and those starting with `192.0.2.`, `198.51.100.`, `203.0.113.` or `2001:db8:` |
| Hardware address | those starting with `00:00:5e:00:53:` |
| Time | in UTC, ending in `Z`, `+00:00` or `+0000` |

A test that needs an example which must be refused puts it together from parts, as `internal/gate/scan_test.go` does.

## Pictures

Pictures for the README go in `docs/images`, named `<name>.png`. Before a commit, before a push and in the history check, the checks accept a picture only if

- it is a PNG file of at most 512 KB and 32 million pixels
- it has only the chunks IHDR, PLTE, tRNS, sRGB, gAMA, IDAT and IEND, with IHDR first and right checksums
- PLTE and tRNS come only with a palette, and sRGB and gAMA only with the values for sRGB colours
- nothing comes after IEND, or after the compressed pixels in IDAT
- Go's `image/png` can read it
- its pixels use every colour of its palette, and the fully transparent ones are black

They don't read a picture as text, because compressed pixels can spell any word by chance. Other binary files are refused, also a picture in another folder or named `.PNG`.

Screenshot tools add chunks with the time, the software or the colour profile of your screen. A refusal names such a chunk. `pngquant --strip` removes them, but gives fully transparent pixels a colour, which is refused. Re-encoding with Go makes them black: read it with `png.Decode`, draw it into an `image.RGBA` with `draw.Draw`, and write that with `png.Encode`. `exiftool -all=` and `sips` leave or add chunks that are refused.

The checks can't see

- what a picture shows, so look at every picture at full size before you commit it
- text in colours that nobody reads as text, such as a strip of grey whose shades are letters, or in colours that are nearly transparent
- data in the way the pixels are stored: in the filters and the compression, in the sizes of the IDAT chunks, and in the bits after the last pixel of a row with 1, 2 or 4 bits per pixel

So they catch mistakes, but not a picture that was made to hide something. Commit only pictures whose making you know, such as screens of the made-up Flipper.

## Rules

- Write the test first, watch it fail, then write the code.
- Use made-up data, never your own.
- Look at every picture and recorded screen before you commit it. The checks can't see a name in a picture.
- Never use `--no-verify` to get past a check. If a check is wrong, fix it in `internal/gate`, with a test.
