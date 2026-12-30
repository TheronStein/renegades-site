# Renegades

[Visit renegades.chaoscore.org](https://renegades.chaoscore.org) · [Theron Steinbrecher](https://theronstein.com/projects#code) · Go · templ · SQLite · htmx

[![Renegades website artwork](static/img/og.jpg)](https://renegades.chaoscore.org)

The home of a Doom capture-the-flag clan. A compact, editable roster sits alongside the [guide to finding the clan mark](content/posts/2026-12-29-the-red-r.md) and [story of the crest](content/pages/crest.md).

## From roster to player card

- [Roster data](content/data/roster.yaml) keeps leaders first, with the other members in alphabetical order. One entry pairs a member’s display name with an icon style.
- [Roster components](views/roster.templ) turn the data into cards. The icons carry the position information, and the two leaders have a visible label.
- [Asset generation](tools/build_assets.py) creates responsive crest and wordmark images, font subsets and social previews from the artwork in [art](art/). The generated files are included.
- [Asset handling](internal/assets/assets.go) fingerprints each file. A new crest gets a new URL so browsers can safely keep older versions in their caches.

## Run locally

Use Go 1.27.4 or newer. Generated Go views, static files and the public content are included.

```sh
go test ./...
go run . import
go run .
```

Open [127.0.0.1:8092](http://127.0.0.1:8092). The import command validates the content and rebuilds the SQLite index in `data/`. The server also runs this step on startup. Set `DATA_DIR` to use a different writable directory.

The [editing guide](content/README.md) covers Markdown and YAML. Run `templ generate` after editing a `.templ` file. On x86-64 Linux, `nix develop` provides the tools and the `site-dev` live reload command. Use `nix build` to package the server.

This is a public source snapshot. Deployment settings stay outside the project. The site includes [htmx](https://htmx.org/) and font notices under [static](static/). Credits for artwork and game content remain with their creators.
