# Release $ARGUMENTS

Execute the SubTrackr release workflow for version $ARGUMENTS.

## Pre-flight

1. Verify you're on the correct branch: `git branch --show-current` should be `$ARGUMENTS`
2. If not, create and checkout: `git checkout -b $ARGUMENTS`
3. Run `gh release list --limit 1` to confirm the previous version

## Collect Contributor PRs

When the release includes external PRs, merge their refs into the version branch instead of merging them on GitHub (AGENTS.md, step 8b):

```bash
git fetch origin "pull/<n>/head:pr-<n>"
git merge --no-ff -m "Merge PR #<n>: <title>" "pr-<n>"
```

They stay open on GitHub: close each with a comment pointing at the release PR, and put `Closes #<n>` in the release PR body.

## Track Work

Create beads issues for each work item in this release:
```bash
bd create --title="Description (#GitHub-issue)" --type=feature --priority=2
```

## Build & Test

1. Run `go build ./cmd/server` to verify compilation
2. Run `gofmt -l $(git diff --name-only --diff-filter=d origin/main -- '*.go')` to check the files this release changes — fix those with `gofmt -w`, and leave other files alone
3. Run `go vet ./...` to check for issues
4. Run `go test ./...` to verify all tests pass
5. Run `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` and update modules with vulnerabilities in code we call. If that raises the `go` line in `go.mod`, raise the Go version everywhere AGENTS.md step 4 lists

## Update the README

Add the release to "What's New" in `README.md`.

## Create Draft Release

```bash
gh release create $ARGUMENTS --draft --title "$ARGUMENTS - Title" --notes "release notes here"
```

Write meaningful release notes covering what's new, bug fixes, and technical changes.

## Commit & Push

1. Stage changed files: `git add <specific files>`
2. Commit with conventional format — NO AI attribution in commit messages:
   ```
   git commit -m "$ARGUMENTS - Release Title

   - Change 1
   - Change 2"
   ```
3. Push: `git push -u origin $ARGUMENTS`

## Create Pull Request

```bash
gh pr create --title "$ARGUMENTS - Title" --body "summary and test plan, Closes #issues"
```

## Comment on Issues

Notify issue reporters:
```bash
gh issue comment <number> --body "Fixed in PR #XX. Description."
```

## Merge & Pin the Release Commit

Merge **everything** destined for the release before pinning `$RELEASE_SHA`: a later push to main cancels the running Docker build for the pinned commit.

Drop `--delete-branch` for pull requests from forks; the branch lives in the contributor's repository.

After CI passes on the PR:

```bash
gh pr merge <pr-number> --merge --delete-branch
git checkout main
git pull --ff-only
RELEASE_SHA=$(git rev-parse HEAD)
```

## Verify Docker Build on Main

Every merge to main triggers `docker-publish.yml`, which pushes `:main` and `:sha-*` images. Do NOT publish until the build for `$RELEASE_SHA` succeeds.

```bash
RUN_ID=$(gh run list --workflow=docker-publish.yml --commit "$RELEASE_SHA" --limit 1 --json databaseId --jq '.[0].databaseId')
gh run watch "$RUN_ID" --exit-status
```

The workflow cancels in-progress runs on the same ref, so a later merge to main can cancel this build. If the run shows as cancelled rather than failed, re-run it (`gh run rerun "$RUN_ID"`) and watch again before publishing.

## Publish (only when the user tells you to)

```bash
# Publish the draft and create its tag at the verified commit, not moving main
gh release edit $ARGUMENTS --target "$RELEASE_SHA" --draft=false

# Verify the published tag resolves to the verified commit
git fetch --tags origin
test "$(git rev-parse '$ARGUMENTS^{commit}')" = "$RELEASE_SHA"
gh release view $ARGUMENTS
```

The published tag triggers a second Docker build for the same commit, publishing the semver image tag (without the leading `v`) and `:latest`. That is the image users pull, so wait for it to succeed before announcing the release:

```bash
RUN_ID=$(gh run list --workflow=docker-publish.yml --branch $ARGUMENTS --limit 1 --json databaseId --jq '.[0].databaseId')
gh run watch "$RUN_ID" --exit-status
```
