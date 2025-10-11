# Agent Instructions

This repo contains a Golang rewrite of a python tool, called `stacky`.

It is used to manage stacks of git branches, which correspond to GitHub pull requests (PR), so you can break up what would otherwise be one large PR into smaller discrete PRs, to make it easier for the code reviewer.  

## Plan

The file `.agent/PLAN.md` contains the execution plan, for what must be done next.

## Code Style

The go version used is v1.25.2, and the code should be written in a a way so it is easily testable.

The CLI is implemented using spf13/cobra, where the `RunE` just invokes a function which has minimal logic. If any validation is needed, it should be done in `PreRunE`.

Terminal coloring is done using the `charmbracelet/lipgloss` module.

Git manipulation is done using the `go-git` module, and GitHub interactions using `github.com/cli/go-gh`.

When using external modules, wrap them in an interface, so that direct calls to the module is avoided, and use maxbrunsfeld/counterfeiter to generate a fake for them.

## Testing

Tests should be written using the testify module, with `require` and `assert`

## Definition of Donw

Before a task is done, it should pass the following checklist:

1. `go generate ./...`
2. `go vet ./...`
3. `gofmt ./...`
4. `go test -coverprofile cover.out ./...` with at least 80%
