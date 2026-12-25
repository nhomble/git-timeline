const REPO_COLORS = [
    'light-dark(#c8320a, #ff8155)',
    'light-dark(#00699e, #4db8f0)',
    'light-dark(#0b7544, #45cf8c)',
    'light-dark(#8a5a00, #f2b632)',
    'light-dark(#b3126f, #ff79bd)',
    'light-dark(#5a6b00, #bcd435)',
    'light-dark(#00757a, #3fd0d0)',
    'light-dark(#7a3b9c, #cf98f0)'
];
const VIEWS = {
    commits: 'Every commit, by when it was written',
    main: 'What landed on the branch, and when. Pick a change to roll back to it'
};

const $ = id => document.getElementById(id);

class Timeline {
    constructor() {
        this.entries = [];
        this.commits = [];
        this.view = 'commits';
        this.repos = [];
        this.expanded = new Set();
        this.groups = {
            repo: { element: $('repo-filter'), selected: new Set(), values: c => [c.repo] },
            author: { element: $('author-filter'), selected: new Set(), values: c => [`${c.author} <${c.email}>`] }
        };
        this.setupEventListeners();

        if ($('commits')) {
            this.show(JSON.parse($('repos-data').textContent), JSON.parse($('commits').textContent));
            return;
        }

        // The server sends an event on connect and whenever commits change.
        const events = new EventSource('/api/events');
        events.onmessage = () => this.refresh();
        events.onerror = () => this.showStatus('Disconnected from git-timeline server. Reconnecting...');
    }

    async refresh() {
        try {
            const [repos, commits] = await Promise.all(['/api/repos', '/api/commits'].map(async url => {
                const response = await fetch(url);
                if (!response.ok) {
                    throw new Error(await response.text());
                }
                return response.json();
            }));
            this.show(repos, commits);
        } catch (error) {
            console.error('Error loading commits:', error);
            this.showStatus(`Error loading commits: ${error.message}`);
        }
    }

    show(repos, entries) {
        this.repos = repos || [];
        this.entries = entries || [];
        this.colors = new Map(this.repos.map((repo, i) => [repo.name, REPO_COLORS[i % REPO_COLORS.length]]));
        this.showStatus('');

        const wanted = location.hash.slice(1);
        this.setView(wanted in VIEWS ? wanted : 'commits');
    }

    setView(view) {
        this.view = view;
        this.commits = this.entries
            .filter(entry => entry.views.includes(view))
            .sort((a, b) => this.dateOf(b) - this.dateOf(a));
        document.querySelector(`[name=view][value=${view}]`).checked = true;
        $('about').textContent = VIEWS[view];
        this.renderHeader();
        this.renderOptions();
        this.applyFilters();
    }

    dateOf(entry) {
        return new Date(this.view === 'commits' ? entry.date : entry.landed);
    }

    showStatus(text) {
        $('loading').textContent = text;
        $('loading').hidden = !text;
    }

    setupEventListeners() {
        $('views').addEventListener('change', event => {
            history.replaceState(null, '', `#${event.target.value}`);
            this.setView(event.target.value);
        });

        $('filters').addEventListener('submit', event => event.preventDefault());
        $('filters').addEventListener('input', event => {
            const { group, value } = event.target.dataset;
            if (group) {
                const { selected } = this.groups[group];
                event.target.checked ? selected.add(value) : selected.delete(value);
            }
            this.applyFilters();
        });

        $('clear').addEventListener('click', () => {
            $('filters').reset();
            Object.values(this.groups).forEach(group => group.selected.clear());
            this.renderOptions();
            this.applyFilters();
            $('toggle').focus();
        });

        this.showSidebar(!matchMedia('(max-width: 900px)').matches);
        $('toggle').addEventListener('click', () => this.showSidebar($('filters').hidden));

        $('timeline').addEventListener('click', event => {
            const button = event.target.closest('[data-copy]');
            if (button) {
                event.preventDefault(); // or the row would open
                this.copy(button);
            }
        });

        // toggle events do not bubble, so listen while they are captured.
        $('timeline').addEventListener('toggle', ({ target }) => {
            target.open ? this.expanded.add(target.dataset.key) : this.expanded.delete(target.dataset.key);
            this.markUndone();
        }, true);
    }

    showSidebar(visible) {
        $('filters').hidden = !visible;
        $('layout').classList.toggle('wide', !visible);
        $('toggle').setAttribute('aria-expanded', visible);
        $('toggle').textContent = visible ? 'Hide filters' : 'Show filters';
    }

    renderHeader() {
        if (this.repos.length > 0) {
            document.title = `${this.repos[0].name} timeline`;
        }
        const newest = this.commits[0];
        const oldest = this.commits[this.commits.length - 1];
        $('range').textContent = newest
            ? [...new Set([oldest, newest].map(c => this.formatDay(this.dateOf(c), true)))].join(' – ')
            : 'No commits yet';

        const all = this.entries
            .filter(entry => entry.views.includes('commits'))
            .sort((a, b) => new Date(b.landed) - new Date(a.landed));
        $('repos').innerHTML = `<table>${this.repos.map(repo => {
            const commits = all.filter(c => c.repo === repo.name);
            const range = [...new Set([commits[commits.length - 1], commits[0]].filter(Boolean).map(c => c.hash.slice(0, 8)))];
            return `
                <tr style="--repo: ${this.colors.get(repo.name)}">
                    <td class="repo">${this.escapeHtml(repo.name)}</td>
                    <td class="range">${range.join(' → ')}</td>
                    <td>${this.plural(commits.length, 'commit')}</td>
                    <td>${(repo.remotes || []).map(remote => this.renderRemote(remote)).join('')}</td>
                </tr>
            `;
        }).join('')}</table>`;
    }

    renderRemote({ name, url }) {
        const href = url.replace(/^git@([^/:]+):(.+?)(\.git)?$/, 'https://$1/$2');
        const text = this.escapeHtml(url);
        const link = /^https?:\/\//.test(href)
            ? `<a href="${this.escapeHtml(href)}" target="_blank" rel="noopener noreferrer">${text}</a>`
            : text;
        return `<span class="remote">${this.escapeHtml(name)} ${link}</span>`;
    }

    renderOptions() {
        for (const [name, group] of Object.entries(this.groups)) {
            const totals = new Map();
            this.commits.flatMap(group.values).forEach(value => totals.set(value, (totals.get(value) || 0) + 1));
            const values = name === 'repo'
                ? this.repos.map(repo => repo.name)
                : [...totals.keys()].sort((a, b) => totals.get(b) - totals.get(a) || a.localeCompare(b));

            group.selected.forEach(value => values.includes(value) || group.selected.delete(value));
            group.element.hidden = values.length < 2;
            group.element.querySelector('.options').innerHTML = values.map(value => {
                const color = name === 'repo' ? `style="--repo: ${this.colors.get(value)}"` : '';
                const label = name === 'author' ? value.replace(/ <[^<]*>$/, '') : value;
                return `
                    <label class="option" ${color} title="${this.escapeHtml(value)}">
                        <input type="checkbox" autocomplete="off" data-group="${name}" data-value="${this.escapeHtml(value)}"
                            ${group.selected.has(value) ? 'checked' : ''}>
                        <span class="label">${this.escapeHtml(label)}</span>
                        <span class="n"></span>
                    </label>
                `;
            }).join('');
        }
    }

    applyFilters() {
        const query = $('search').value.toLowerCase();
        const from = $('date-from').value && new Date(`${$('date-from').value}T00:00`);
        const to = $('date-to').value && new Date(`${$('date-to').value}T23:59:59.999`);

        const found = this.commits.filter(commit => {
            const date = this.dateOf(commit);
            if ((from && date < from) || (to && date > to)) {
                return false;
            }
            const changes = [...(commit.merged || []), ...(commit.bumps || []).flatMap(bump => bump.changes)];
            return [commit, ...changes].flatMap(c => [c.message, c.author, c.hash]).concat(commit.files || [])
                .join(' ').toLowerCase().includes(query);
        });

        const groups = Object.values(this.groups);
        const allows = (group, commit) => group.selected.size === 0 || group.values(commit).some(value => group.selected.has(value));

        // Each option counts what it would show given the other filters.
        groups.forEach(group => {
            const others = groups.filter(other => other !== group);
            const counts = new Map();
            found.filter(c => others.every(other => allows(other, c)))
                .flatMap(group.values).forEach(value => counts.set(value, (counts.get(value) || 0) + 1));
            group.element.querySelectorAll('.option').forEach(option => {
                const n = counts.get(option.querySelector('input').dataset.value) || 0;
                option.querySelector('.n').textContent = n;
                option.classList.toggle('none', n === 0);
            });
        });

        const shown = found.filter(commit => groups.every(group => allows(group, commit)));
        const total = this.commits.length;
        const noun = this.view === 'main' ? 'change' : 'commit';
        $('count').textContent = shown.length === total
            ? this.plural(total, noun)
            : `${shown.length} of ${this.plural(total, noun)}`;
        $('clear').hidden = !(query || from || to || groups.some(group => group.selected.size > 0));
        this.renderTimeline(shown);
    }

    renderTimeline(commits) {
        if (commits.length === 0) {
            $('timeline').innerHTML = this.commits.length ? '<p class="empty">Nothing matches your filters.</p>' : '';
            return;
        }

        const tracks = this.repos.map(repo => repo.name).filter(name => commits.some(c => c.repo === name));
        $('timeline').innerHTML = this.view === 'main' && tracks.length > 1
            ? this.renderTracks(commits, tracks)
            : this.renderRows(commits);
        this.markUndone();
    }

    // Changes that landed after this one in the same repository, newest first.
    // Entries keep the order of git log --first-parent.
    landedAfter(commit) {
        const landed = this.entries.filter(entry => entry.repo === commit.repo && entry.views.includes('main'));
        return landed.slice(0, landed.findIndex(entry => entry.hash === commit.hash));
    }

    // Crosses out what rolling back to the picked changes would undo.
    markUndone() {
        const undone = new Set();
        if (this.view === 'main') {
            this.commits.filter(commit => this.expanded.has(this.keyOf(commit)))
                .forEach(commit => this.landedAfter(commit).forEach(later => undone.add(this.keyOf(later))));
        }
        $('timeline').querySelectorAll('details').forEach(details =>
            details.classList.toggle('undone', undone.has(details.dataset.key)));
    }

    keyOf(commit) {
        return `${this.view} ${commit.repo} ${commit.hash}`;
    }

    renderRows(commits) {
        const single = this.repos.length < 2;
        return `<div class="rows ${single ? 'single' : ''}">${commits.map((commit, i) => {
            const day = this.formatDay(this.dateOf(commit));
            const sameDay = i > 0 && this.formatDay(this.dateOf(commits[i - 1])) === day;
            return this.renderDetails(commit, 'row', `
                <span class="when ${sameDay ? 'same-day' : ''}">
                    <span class="day">${day}</span>
                    ${this.renderTime(commit)}
                </span>
                ${this.renderMessage(commit)}
                <span class="meta">
                    ${single ? '' : `<span class="repo">${this.escapeHtml(commit.repo)}</span>`}
                    <span class="author">${this.escapeHtml(commit.author)}</span>
                    ${this.renderHash(commit.hash)}
                </span>
            `);
        }).join('')}</div>`;
    }

    // One column per repository and one row per day, so that changes made around
    // the same time are next to each other.
    renderTracks(commits, tracks) {
        const days = new Map();
        commits.forEach(commit => {
            const day = this.formatDay(this.dateOf(commit));
            days.set(day, [...(days.get(day) || []), commit]);
        });
        const name = track => `<span class="repo" style="--repo: ${this.colors.get(track)}">${this.escapeHtml(track)}</span>`;

        return `<div class="tracks" style="--tracks: ${tracks.length}">
            <div class="track-name"></div>
            ${tracks.map(track => `<div class="track-name">${name(track)}</div>`).join('')}
            ${[...days].map(([day, dayCommits]) => `
                <div class="day">${day}</div>
                ${tracks.map(track => {
                    const changes = dayCommits.filter(commit => commit.repo === track);
                    return `<div class="cell ${changes.length ? '' : 'none'}">
                        ${name(track)}
                        ${changes.map(commit => this.renderDetails(commit, 'change', `
                            ${this.renderMessage(commit)}
                            <span class="meta">
                                ${this.renderTime(commit)}
                                <span class="author">${this.escapeHtml(commit.author)}</span>
                                ${this.renderHash(commit.hash)}
                            </span>
                        `)).join('')}
                    </div>`;
                }).join('')}
            `).join('')}
        </div>`;
    }

    renderDetails(commit, type, summary) {
        const key = this.keyOf(commit);
        // Details that share a name close each other, so each repository has one pick.
        const name = this.view === 'main' ? `name="${this.escapeHtml(commit.repo)}"` : '';
        return `
            <details class="${type}" ${name} data-key="${this.escapeHtml(key)}" style="--repo: ${this.colors.get(commit.repo)}"
                ${this.expanded.has(key) ? 'open' : ''}>
                <summary>${summary}</summary>
                <div class="detail">${this.renderDetail(commit)}</div>
            </details>
        `;
    }

    renderTime(commit) {
        const date = this.dateOf(commit);
        const time = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
        return `<time title="${date.toLocaleString()}">${time}</time>`;
    }

    renderMessage(commit) {
        const notes = [];
        if (this.view === 'main') {
            if (commit.merged) {
                notes.push(this.plural(commit.merged.length, 'commit'));
            }
            (commit.bumps || []).forEach(({ repo, from, rolledBack, changes }) => {
                const moved = !from ? 'added' : rolledBack ? 'rolled back' : `+${changes.length || '?'}`;
                notes.push(`${this.withoutBranch(repo)} ${moved}`);
            });
        }
        const note = notes.length ? ` <span class="note">${this.escapeHtml(notes.join(', '))}</span>` : '';
        return `<span class="message">${this.escapeHtml(commit.message)}${note}</span>`;
    }

    // The command runs in the repository's own clone. It undoes everything that
    // landed later in a single commit, so that the rollback itself is easy to
    // undo. It stops if anything is staged, because that would be committed too.
    renderRollback(commit) {
        const sha = this.renderCopyable(commit.hash);
        const later = this.landedAfter(commit);
        if (later.length === 0) {
            return `${sha}<p>This is the latest change.</p>`;
        }
        const hash = commit.hash.slice(0, 12);
        const command = `git diff --cached --stat --exit-code && git revert -n -m 1 $(git rev-list --first-parent ${hash}..HEAD) && git commit -m "Roll back to ${hash}"`;
        return `${sha}
            <p>Rolling back to here undoes ${this.plural(later.length, 'later change')}:</p>
            ${this.renderCopyable(command)}`;
    }

    renderHash(hash) {
        return `<button type="button" class="hash" data-copy="${hash}" title="Copy ${hash}">${hash.slice(0, 8)}</button>`;
    }

    renderCopyable(text) {
        const escaped = this.escapeHtml(text);
        return `<p class="copyable"><code>${escaped}</code><button type="button" data-copy="${escaped}">Copy</button></p>`;
    }

    async copy(button) {
        const text = button.dataset.copy;
        let copied = true;
        try {
            await navigator.clipboard.writeText(text);
        } catch {
            // The clipboard API is missing when the server is opened over plain
            // HTTP from another machine.
            const area = document.createElement('textarea');
            area.value = text;
            button.after(area);
            area.select();
            copied = document.execCommand('copy');
            area.remove();
        }
        const label = button.dataset.label || button.textContent;
        button.dataset.label = label;
        button.textContent = copied ? 'Copied' : 'Failed';
        clearTimeout(button.timer);
        button.timer = setTimeout(() => { button.textContent = label; }, 1500);
    }

    renderChanges(changes, note) {
        return `<ul class="changes">${changes.map(c => `
            <li>
                ${this.renderHash(c.hash)}
                <span>${this.escapeHtml(c.message)}</span>
                <span class="author">${this.escapeHtml(c.author)}, ${note(c)}</span>
            </li>
        `).join('')}</ul>`;
    }

    renderDetail(commit) {
        const files = (commit.files || []).map(file => `<li>${this.escapeHtml(file)}</li>`).join('');
        const fileList = `<ul class="files">${files || '<li>No files changed</li>'}</ul>`;
        if (this.view !== 'main') {
            return fileList;
        }

        const merged = commit.merged
            ? this.renderChanges(commit.merged, c => `written ${this.formatDay(c.date)}`)
            : '';
        const bumps = (commit.bumps || []).map(({ repo, from, to, rolledBack, changes }) => {
            const range = [from, to].filter(Boolean).map(hash => hash.slice(0, 8)).join(' → ');
            return `
                <p><span class="repo" style="--repo: ${this.colors.get(repo)}">${this.escapeHtml(this.withoutBranch(repo))}</span>
                    <span class="range">${range}</span>${rolledBack ? ' rolled back, removing:' : ''}</p>
                ${changes.length
                    ? this.renderChanges(changes, c => `landed ${this.formatDay(c.date)}`)
                    : '<p>These commits are not in the local submodule.</p>'}
            `;
        }).join('');
        return `${this.renderRollback(commit)}${merged}${bumps}${fileList}`;
    }

    formatDay(value, withYear = false) {
        const date = new Date(value);
        const year = withYear || date.getFullYear() !== new Date().getFullYear() ? { year: 'numeric' } : { weekday: 'short' };
        return date.toLocaleDateString([], { day: 'numeric', month: 'short', ...year });
    }

    withoutBranch(name) {
        return name.replace(/ \([^()]*\)$/, '');
    }

    plural(n, noun) {
        return `${n} ${noun}${n === 1 ? '' : 's'}`;
    }

    escapeHtml(text) {
        const div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML.replace(/"/g, '&quot;');
    }
}

document.addEventListener('DOMContentLoaded', () => {
    new Timeline();
});
