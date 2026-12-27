# Contributing

Thank you for helping keep this guide accurate.

## What is most useful

1. **Corrections.** If a claim is wrong, outdated for the current Go release,
   or misleading, open an issue. Include a source: a section of the Go spec or
   memory model, a line of runtime source at a tagged release, a Go blog post,
   or a small program that shows the behaviour.
2. **Clearer explanations or diagrams** for something that is accurate but hard
   to follow.
3. **Better examples**: smaller, more deterministic, or demonstrating the point
   more directly.

New chapters are welcome too; please open an issue first to agree on scope.

## Rules for content

- Write original explanations. Do not copy text from other books, blogs or
  repositories. Quote Go source or documentation only briefly, and link to it.
- Every non-trivial claim must be checkable. Prefer links to `go.dev`, the
  spec, and `github.com/golang/go/blob/<release tag>/...` over unofficial
  sources.
- If something is simplified, say so in the chapter's "Simplifications"
  section. If you are not sure, leave it out.
- Name the Go version when behaviour is version specific.
- Plain tone: no emoji, no hype.

## Chapter format

Chapters live in `docs/chapters/NN-slug.md` and are the single source for both
GitHub and the website. Each one has:

- front matter with a `title` and a `description` (under 160 characters)
- right after the H1, an "In one minute" box (`> [!TIP]`, then `> **In one minute**`)
  with 3 or 4 plain-language bullets: the core idea and why it matters
- a short explanation and at least one Mermaid diagram
- a link to its example in `examples/NN-slug/`
- "Common misconceptions", "Check yourself" (answers in `<details markdown="1">`)
  and "References"

Link to other chapters with relative `.md` links, so they work on GitHub; the
site turns them into page links. Link to examples with absolute GitHub URLs,
because the site only publishes `docs/`.

A new chapter needs no site configuration: the sidebar, numbering, social
image and structured data come from the file name and front matter. Add it to
the list in `docs/index.md` and the table in `README.md`.

## Example format

- `package main` in `examples/NN-slug/`, runnable with `go run .`
- tests or benchmarks that demonstrate the point, deterministic enough to pass
  in CI every time
- code that intentionally fails (for example a data race) goes behind a build
  tag so `go test ./...` stays green

## Before opening a pull request

```sh
gofmt -l .                 # should print nothing
go vet ./...
go test ./...
go test -race ./...        # needs cgo on some platforms
(cd website && npm run build)  # see README for setup
```

By contributing you agree that text is licensed under CC BY 4.0 and code under
the MIT License, as described in `LICENSE-TEXT` and `LICENSE-CODE`.
