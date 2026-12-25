# Models, voices and their files

Every model is described by one file in `catalog`. The app builds its screen, its downloads and its fit check from that file. The format is `ModelSpec` in `internal/core/spec.go`, with a comment on every field.

## Where the files come from

| Place | Address | Order |
|---|---|---|
| Hugging Face | `sources` in the catalog: a repository and a full commit id | first |
| Our copy | the release [models-v1](https://github.com/ethanpil/teeter-totter/releases/tag/models-v1), by the `mirror` name of the file | second, or first with `"preferMirror": true` |
| Other addresses | `urls` | last |

All of them serve the same bytes: the app accepts a file only if its size and sha256 match the catalog. Use `preferMirror` for files that a volunteer converted and might take away.

## Try something without changing the app

Put a catalog file into the folder `catalog` inside the app's data folder. It is read at the next start, next to the built-in ones. It needs an `id` that is not taken and an `engine` that the app has. If the model does not appear, `log.txt` in the data folder says what is wrong with the file.

## Add a voice or a version of a known model

1. Do not edit `catalog/*.json` by hand. Programs write them:

   | File | Written by | From |
   |---|---|---|
   | `piper.json` | `go run ./tools/pipercatalog` | `tools/pipercatalog/voices.json` |
   | `kokoro.json`, `kitten.json` | `go run ./tools/stylettscatalog` | `tools/stylettscatalog/files.json` |
   | `supertonic.json` | `go run ./tools/supertoniccatalog` | `tools/supertoniccatalog/files.json` |
   | `pocket.json` | `go run ./tools/pocketcatalog` | `tools/pocketcatalog/files.json` |
   | `phonon.json` | `go run ./tools/phononcatalog` | `tools/phononcatalog/files.json` |
   | `chatterbox.json` | `go run ./tools/chatterboxcatalog` | `tools/chatterboxcatalog/files.json` |
   | `qwen.json` | `go run ./tools/qwencatalog` | `tools/qwencatalog/files.json` |

   A new model gets a folder of its own in `tools`, named after the model.
2. Add the file with its size and sha256. Hugging Face shows both on the page of a file. Pin the commit, never a branch.
3. Read the licence yourself. Mark a voice `nonCommercial` if it is not free for every use, and `licenceUnsure` if its source does not say clearly.
4. Run the program again, then `go test ./...`. A test complains when a catalog file and its program differ.
5. Listen to it.

A new family of models also needs an engine: see "Layers" in `ARCHITECTURE.md`, and `internal/engines/kitten` as a short example.

## Copy files into our release

Copies keep the app working when a repository disappears. Give the file a `mirror` name in the catalog. After the change is on `main`, the workflow `Model files` adds the file to the release by itself. The rules are checked by `go test ./tools/mirror`:

- **The licence must clearly allow it.** Files of voices marked `nonCommercial` or `licenceUnsure` are refused.
- **The makers must be credited.** Each model has a folder `tools/mirror/notices/<model id>`. `NOTICE.txt` names the makers, the repositories, the licence, every voice with a licence of its own, and every file that we changed. Put the licence texts beside it, and the model cards for Piper. All of it is joined into one file and published with the models.
- **A name is used once, for ever.** Files in the release are never replaced or removed, because older versions of the app still ask for them. A new version of a file needs a new name.
- **Plain names only:** letters, digits, dots, hyphens and underscores, starting with the model id. GitHub changes other characters without a warning.
- **Below 2 GiB** for each file, and at most 1,000 files in the release.

## Convert a file ourselves

Some files exist nowhere else, for example the small version of Kokoro. They have a `mirror` name but no `source`. The workflow makes them from pinned originals.

1. Write `tools/convert/<name>.py`. It is called with two folders:

   ```sh
   python <name>.py <folder with the originals> <folder for the results>
   ```

   The originals have the same paths as in their repository.
2. Add one line to `tools/convert/conversions.json`:

   | Field | Meaning |
   |---|---|
   | `script` | name of the script |
   | `repo`, `revision` | Hugging Face repository and full commit id |
   | `inputs` | originals, each as `[path, size, sha256]` |
   | `outputs` | for each file that the script writes, its name in the release |

3. If you need another Python package, add it with an exact version to `requirements.in`, and make `requirements.txt` again in `tools/convert`:

   ```sh
   uv pip compile --generate-hashes --universal --python-version 3.12 --no-header requirements.in -o requirements.txt
   ```

4. Run the script twice, and once more on another computer if you can. The results must be the same to the last byte: no dates, no random numbers, no folder names inside. Put their size and sha256 into the catalog. The workflow stops if it gets anything else.
5. Say in `NOTICE.txt` what was changed. Most licences ask for that.

To compare all conversions with the catalog, name a folder with copies of Hugging Face repositories and a Python that has the packages:

```sh
python3 -m venv /tmp/convert && /tmp/convert/bin/pip install --require-hashes -r tools/convert/requirements.txt
TT_MODELS=<folder> TT_PYTHON=/tmp/convert/bin/python go test -run Conversions -v ./tools/mirror
```

Until the workflow has run, the app offers the new version but cannot download it. It then says that the file is not available at the moment and suggests another version or model.

## The program behind the workflow

```sh
go run ./tools/mirror            # prints what is missing, and changes nothing
go run ./tools/mirror -upload    # adds it; needs gh, and permission to write
go run ./tools/mirror -check     # asks for every file as the app does, without a key
```

It works on one file at a time, so it needs free disk space for the largest conversion only. It can be stopped and started again at any time.

| Message | What to do |
|---|---|
| the release has another file of that name | Give the new file a new `mirror` name. |
| an earlier upload was broken off | Run the `gh release delete-asset` command in the message. This removes a file that nobody could download, and it is the only case in which something is deleted. |
| the catalog says … Were the packages of requirements.txt used? | Install exactly those packages. If they were used, the script is not reproducible. |
| a source is gone | Use another source, or remove the file from the catalog. Files that are in the release already are not fetched again. |

Do not turn on immutable releases in the settings of the repository. Nothing could be added to `models-v1` afterwards.
