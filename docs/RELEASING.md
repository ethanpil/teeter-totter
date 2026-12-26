# Making a release

GitHub Actions does the work: `.github/workflows/release.yml` runs all tests, asks for every model file, builds the packages, tries them, publishes them, and then downloads and tries them again.

## Steps

1. Look at the [Actions page](https://github.com/ethanpil/teeter-totter/actions). The last runs of **CI** and **Model files** on `main` must be green. If a model file cannot be downloaded, nothing is published; start **Model files** then.
2. Change `build/release/notes.md`: what is new, and what is not tested yet. `@VERSION@` becomes the version. The text stays readable for somebody who never used the app. Commit and push it.
3. Open **Release** on the Actions page, choose **Run workflow**, and type the version, for example `0.1.0-beta.1`. The workflow makes the tag `v0.1.0-beta.1` itself, just before it publishes.
4. Wait for one to two hours. If the run is green, the release is public and was tried on all three systems.

A tag that you push starts the same workflow:

```sh
git tag v0.1.0-beta.1 && git push origin v0.1.0-beta.1
```

## Versions

| Version | Meaning |
|---|---|
| `0.1.0-beta.1` | A test version, because of the hyphen. It is marked as a pre-release. The app tells only people who use a test version about it. |
| `0.1.0` | It becomes the latest release, and the app tells everybody about it. |

Count upwards: `0.1.0-beta.1`, `0.1.0-beta.2`, `0.1.0`, `0.1.1`. Write `beta.10`, not `beta10`, or the app takes it for older than `beta9`.

## What the workflow does

| Job | What it does |
|---|---|
| Version | Checks the form of the version. Stops if it is published already, or if its tag is at another commit. |
| Packages | Everything in `ci.yml`. If anything fails, nothing is published. |
| Model files | Asks for every model file as the app does. If one is missing, nothing is published. |
| Publish | Checks that all files are there, writes `SHA256SUMS.txt`, and has GitHub sign a statement that the files were built here. Then it makes a draft, uploads the files, downloads them again to compare, makes the tag, and publishes. |
| Published files | Downloads everything from the public addresses on Windows, an Intel Mac and a Mac with Apple silicon, checks the sums, and starts the app. |
| The release is public, but something is wrong | Only runs, and fails, if the last one did. |

These files are published:

| File | Why |
|---|---|
| `…-windows-x64-setup.exe`, `…-windows-x64-portable.zip`, `…-mac-apple-silicon.dmg`, `…-mac-intel.dmg` | The app |
| `SHA256SUMS.txt` | To check the others |
| `…-source.tar.gz` | The GPL asks for the source code of the app with its build scripts |
| `espeak-ng-….tar.gz`, `lame-….tar.gz` | The GPL and the LGPL ask for their source code |
| `…-licences.zip` | The licence texts of all parts. They are in every package too |

The notes name the places of all other source code, and must go on doing so.

## If something goes wrong

| Problem | What to do |
|---|---|
| A job failed by accident, for example because a server did not answer | Open the run and choose **Re-run failed jobs**. A draft that was left behind is replaced. |
| A test found a real fault | Correct it on `main` and start the workflow again with the same version, because nothing was published. If you had pushed the tag yourself, remove it first: `git push origin :refs/tags/v0.1.0-beta.1` and `git tag -d v0.1.0-beta.1`. |
| "The tag … is at commit …" | The same: the tag is from an earlier try. Remove it, unless it is right and you started the workflow on the wrong commit. |
| GitHub refuses to make the tag | Push the tag yourself, as above. |
| The job **Model files** is red | Start the workflow **Model files**, wait until it is green, and run the failed jobs again. |
| The release is public, but something is wrong | Read the red job first. If a server was slow, run the failed jobs again. If the app itself is broken, open the release, choose **Edit**, and write that at the top of the notes, or delete the release. Then publish a new version. |

A published version is never replaced: people have its checksums, and copies of it exist. Use the next number. Do not use a number again after deleting its release either.

Do not turn on immutable releases in the settings of the repository, see `MODELS.md`.

## Try the scripts without publishing

```sh
build/release/test.sh                                              # release.sh, with a pretended GitHub
VERSION=0.0.0-test build/release/sources.sh build/out/packages     # the files for the licences
VERSION=0.1.0-beta.1 GITHUB_REPOSITORY=ethanpil/teeter-totter \
  build/release/release.sh download build/out/published            # a published version, as everybody gets it
```
