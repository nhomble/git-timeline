# git-timeline

## usage

as a `git` plugin, just make sure `git-timeline` is on your `$PATH`.

- `git timeline` to print all changes including submodules to stdout
- `git timeline serve` to serve a browser view

### tracking multiple repositories

Create another tracking repository `parent` and then `git submodule add` all the child repositories you want to track. Then you can
use `git-timeline` within `parent` to track all changes.

