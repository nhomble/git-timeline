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

const $ = id => document.getElementById(id);

class Timeline {
    constructor() {
        this.commits = [];
        this.repos = [];
        this.expanded = new Set();
        this.groups = {
            repo: { element: $('repo-filter'), selected: new Set(), value: c => c.repo },
            author: { element: $('author-filter'), selected: new Set(), value: c => `${c.author} <${c.email}>` }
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

    show(repos, commits) {
        this.repos = repos || [];
        this.commits = (commits || []).sort((a, b) => new Date(b.date) - new Date(a.date));
        this.colors = new Map(this.repos.map((repo, i) => [repo.name, REPO_COLORS[i % REPO_COLORS.length]]));
        this.showStatus('');
        this.renderHeader();
        this.renderOptions();
        this.applyFilters();
    }

    showStatus(text) {
        $('loading').textContent = text;
        $('loading').hidden = !text;
    }

    setupEventListeners() {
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
            ? [...new Set([oldest, newest].map(c => this.formatDay(c.date, true)))].join(' – ')
            : 'No commits yet';

        $('repos').innerHTML = `<table>${this.repos.map(repo => {
            const commits = this.commits.filter(c => c.repo === repo.name);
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
            this.commits.map(group.value).forEach(value => totals.set(value, (totals.get(value) || 0) + 1));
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
            const date = new Date(commit.date);
            if ((from && date < from) || (to && date > to)) {
                return false;
            }
            return [commit.message, commit.author, commit.hash, ...(commit.files || [])]
                .join(' ').toLowerCase().includes(query);
        });

        const groups = Object.values(this.groups);
        const allows = (group, commit) => group.selected.size === 0 || group.selected.has(group.value(commit));

        // Each option counts what it would show given the other filters.
        groups.forEach(group => {
            const others = groups.filter(other => other !== group);
            const counts = new Map();
            found.filter(c => others.every(other => allows(other, c)))
                .map(group.value).forEach(value => counts.set(value, (counts.get(value) || 0) + 1));
            group.element.querySelectorAll('.option').forEach(option => {
                const n = counts.get(option.querySelector('input').dataset.value) || 0;
                option.querySelector('.n').textContent = n;
                option.classList.toggle('none', n === 0);
            });
        });

        const shown = found.filter(commit => groups.every(group => allows(group, commit)));
        const total = this.commits.length;
        $('count').textContent = shown.length === total
            ? this.plural(total, 'commit')
            : `${shown.length} of ${this.plural(total, 'commit')}`;
        $('clear').hidden = !(query || from || to || groups.some(group => group.selected.size > 0));
        this.renderTimeline(shown);
    }

    renderTimeline(commits) {
        if (commits.length === 0) {
            $('timeline').innerHTML = this.commits.length ? '<p class="empty">Nothing matches your filters.</p>' : '';
            return;
        }

        $('timeline').innerHTML = this.renderRows(commits);
    }

    renderRows(commits) {
        const single = this.repos.length < 2;
        return `<div class="rows ${single ? 'single' : ''}">${commits.map((commit, i) => {
            const day = this.formatDay(commit.date);
            const sameDay = i > 0 && this.formatDay(commits[i - 1].date) === day;
            return this.renderDetails(commit, `
                <span class="when ${sameDay ? 'same-day' : ''}">
                    <span class="day">${day}</span>
                    ${this.renderTime(commit)}
                </span>
                <span class="message">${this.escapeHtml(commit.message)}</span>
                <span class="meta">
                    ${single ? '' : `<span class="repo">${this.escapeHtml(commit.repo)}</span>`}
                    <span class="author">${this.escapeHtml(commit.author)}</span>
                    <span class="hash">${commit.hash.slice(0, 8)}</span>
                </span>
            `);
        }).join('')}</div>`;
    }

    renderDetails(commit, summary) {
        const key = `${commit.repo} ${commit.hash}`;
        return `
            <details class="row" data-key="${this.escapeHtml(key)}" style="--repo: ${this.colors.get(commit.repo)}"
                ${this.expanded.has(key) ? 'open' : ''}>
                <summary>${summary}</summary>
                <div class="detail">${this.renderDetail(commit)}</div>
            </details>
        `;
    }

    renderTime(commit) {
        const date = new Date(commit.date);
        const time = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
        return `<time title="${date.toLocaleString()}">${time}</time>`;
    }

    renderDetail(commit) {
        const files = (commit.files || []).map(file => `<li>${this.escapeHtml(file)}</li>`).join('');
        return `<ul class="files">${files || '<li>No files changed</li>'}</ul>`;
    }

    formatDay(value, withYear = false) {
        const date = new Date(value);
        const year = withYear || date.getFullYear() !== new Date().getFullYear() ? { year: 'numeric' } : { weekday: 'short' };
        return date.toLocaleDateString([], { day: 'numeric', month: 'short', ...year });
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
