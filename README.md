# git-timeline

> [!IMPORTANT]
> This project is archived.

## usage

as a `git` plugin, just make sure `git-timeline` is on your `$PATH`.

- `git timeline` to print all changes including submodules to stdout
- `git timeline server` to serve a browser view that reloads when commits change
- `git timeline -o html > timeline.html` to save that view as one file you can open or share
- `git timeline -h` for all options (`--help` makes git look for a man page)

The server prints its URL so you can open it in any browser or webview. Add `-O` to open your default browser.
It only listens on `127.0.0.1` unless you pass `--bind`.

The HTML file works offline and shows the commits from when it was made. It includes author emails, file paths and remote URLs.

### tracking multiple repositories

Create another tracking repository `parent` and then `git submodule add` all the child repositories you want to track. Then you can
use `git-timeline` within `parent` to track all changes. Run `git submodule update --remote` to bring in their latest commits.

Otherwise, `git-timeline` will work on a single repository as well, although you'd probably end up using `git log --graph` in this case.