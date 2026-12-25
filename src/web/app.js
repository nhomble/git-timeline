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
const LANE_WIDTH = 20;
const MAX_LANES = 8;
const STOP_CENTER = 19;

const VIEWS = {
    landed: 'Merges and direct commits, by when they reached the branch',
    bumps: 'When the parent moved a submodule to another commit',
    commits: 'Every commit, by when it was written'
};

const $ = id => document.getElementById(id);

class Timeline {
    constructor() {
        this.entries = [];
        this.commits = [];
        this.view = 'landed';
        this.repos = [];
        this.expanded = new Set();
        this.groups = {
            repo: { element: $('repo-filter'), selected: new Set(), values: c => this.reposOf(c) },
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

        const hasBumps = this.entries.some(entry => entry.views.includes('bumps'));
        document.querySelector('[name=view][value=bumps]').parentElement.hidden = !hasBumps;
        const wanted = location.hash.slice(1);
        this.setView(wanted in VIEWS && (wanted !== 'bumps' || hasBumps) ? wanted : 'landed');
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

    // A bump belongs to the parent and to every submodule it moved.
    reposOf(entry) {
        const bumped = this.view === 'bumps' ? entry.bumps.map(bump => bump.repo) : [];
        return [entry.repo, ...bumped];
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

        // toggle events do not bubble, so listen while they are captured.
        $('timeline').addEventListener('toggle', ({ target }) => {
            target.open ? this.expanded.add(target.dataset.key) : this.expanded.delete(target.dataset.key);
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
        const noun = { landed: 'change', bumps: 'bump', commits: 'commit' }[this.view];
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

        const names = this.repos.map(repo => repo.name).filter(name => commits.some(c => this.reposOf(c).includes(name)));
        const lanes = names.length <= MAX_LANES ? names : [];
        const spans = lanes.map(name => ({
            first: commits.findIndex(c => this.reposOf(c).includes(name)),
            last: commits.findLastIndex(c => this.reposOf(c).includes(name)),
            color: this.colors.get(name)
        }));

        $('timeline').style.setProperty('--lanes', `${Math.max(lanes.length, 1) * LANE_WIDTH}px`);
        $('timeline').style.setProperty('--repo-column', this.repos.length > 1 ? '11rem' : '0px');
        $('timeline').innerHTML = commits.map((commit, i) => {
            const sameDay = i > 0 && this.formatDay(this.dateOf(commits[i - 1])) === this.formatDay(this.dateOf(commit));
            const lines = spans.map(({ first, last, color }, lane) => {
                if (i < first || i > last || first === last) {
                    return null;
                }
                const top = i === first ? STOP_CENTER : 0;
                const height = i === last ? `${STOP_CENTER}px` : '100%';
                return `linear-gradient(${color}, ${color}) ${lane * LANE_WIDTH + 8}px ${top}px / 4px ${height} no-repeat`;
            }).filter(Boolean).join(', ');
            return this.renderCommit(commit, sameDay, lines, lanes);
        }).join('');
    }

    renderStops(commit, lanes) {
        const stops = lanes.length ? this.reposOf(commit) : [commit.repo];
        const x = name => Math.max(lanes.indexOf(name), 0) * LANE_WIDTH + 3;
        const all = stops.map(x);
        const left = Math.min(...all);
        const link = stops.length > 1
            ? `<span class="link" style="left: ${left + 7}px; width: ${Math.max(...all) - left}px"></span>`
            : '';
        return link + stops.map(name =>
            `<span class="stop" style="--repo: ${this.colors.get(name)}; left: ${x(name)}px"></span>`).join('');
    }

    renderRepoCell(commit) {
        if (this.repos.length < 2) {
            return '';
        }
        const labels = this.view === 'bumps'
            ? commit.bumps.map(({ repo, from, rolledBack, changes }) => [repo, !from ? 'added' : rolledBack ? 'rolled back' : `+${changes.length || '?'}`])
            : [[commit.repo, '']];
        return `<span class="moved">${labels.map(([name, note]) => {
            const label = note ? `${this.withoutBranch(name)} ${note}` : name;
            return `<span class="repo" style="--repo: ${this.colors.get(name)}" title="${this.escapeHtml(name)}">${this.escapeHtml(label)}</span>`;
        }).join(' ')}</span>`;
    }

    renderChanges(changes, note) {
        return `<ul class="changes">${changes.map(c => `
            <li>
                <span class="hash">${c.hash.slice(0, 8)}</span>
                <span>${this.escapeHtml(c.message)}</span>
                <span class="author">${this.escapeHtml(c.author)}, ${note(c)}</span>
            </li>
        `).join('')}</ul>`;
    }

    renderDetail(commit) {
        if (this.view === 'bumps') {
            return commit.bumps.map(({ repo, from, to, rolledBack, changes }) => {
                const range = [from, to].filter(Boolean).map(hash => hash.slice(0, 8)).join(' → ');
                const note = c => {
                    const landed = `landed ${this.formatDay(c.date)}`;
                    const waited = this.dateOf(commit) - new Date(c.date);
                    return rolledBack || waited < 0 ? landed : `${landed}, picked up ${this.formatWait(waited)}`;
                };
                return `
                    <p><span class="repo" style="--repo: ${this.colors.get(repo)}">${this.escapeHtml(this.withoutBranch(repo))}</span>
                        <span class="range">${range}</span>${rolledBack ? ' rolled back, removing:' : ''}</p>
                    ${changes.length ? this.renderChanges(changes, note) : '<p>These commits are not in the local submodule.</p>'}
                `;
            }).join('');
        }

        const merged = this.view === 'landed' && commit.merged
            ? this.renderChanges(commit.merged, c => `written ${this.formatDay(c.date)}`)
            : '';
        const files = (commit.files || []).map(file => `<li>${this.escapeHtml(file)}</li>`).join('');
        return `${merged}<ul class="files">${files || '<li>No files changed</li>'}</ul>`;
    }

    renderCommit(commit, sameDay, lines, lanes) {
        const date = this.dateOf(commit);
        const time = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
        const key = `${commit.repo} ${commit.hash}`;
        const merged = this.view === 'landed' && commit.merged
            ? ` <span class="author">${this.plural(commit.merged.length, 'commit')}</span>`
            : '';

        return `
            <details data-key="${this.escapeHtml(key)}" class="${sameDay ? 'same-day' : ''}"
                style="--repo: ${this.colors.get(commit.repo)}" ${this.expanded.has(key) ? 'open' : ''}>
                <summary>
                    <span class="when">
                        <span class="day">${this.formatDay(date)}</span>
                        <time title="${date.toLocaleString()}">${time}</time>
                    </span>
                    <span class="lanes" style="background: ${lines || 'none'}">
                        ${this.renderStops(commit, lanes)}
                    </span>
                    <span class="message">${this.escapeHtml(commit.message)}${merged}</span>
                    <span class="meta">
                        ${this.renderRepoCell(commit)}
                        <span class="author">${this.escapeHtml(commit.author)}</span>
                        <span class="hash">${commit.hash.slice(0, 8)}</span>
                    </span>
                </summary>
                <div class="detail">${this.renderDetail(commit)}</div>
            </details>
        `;
    }

    formatDay(value, withYear = false) {
        const date = new Date(value);
        const year = withYear || date.getFullYear() !== new Date().getFullYear() ? { year: 'numeric' } : { weekday: 'short' };
        return date.toLocaleDateString([], { day: 'numeric', month: 'short', ...year });
    }

    formatWait(ms) {
        const hours = Math.floor(ms / 3600000);
        if (hours < 1) {
            return 'within the hour';
        }
        return hours < 48 ? `${this.plural(hours, 'hour')} later` : `${Math.floor(hours / 24)} days later`;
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
