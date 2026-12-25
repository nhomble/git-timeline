class GitOops {
    constructor() {
        this.commits = [];
        this.filteredCommits = [];
        this.authorColors = new Map();
        this.expanded = new Set();
        this.init();
    }

    init() {
        this.setupEventListeners();

        const exported = document.getElementById('commits');
        if (exported) {
            this.showCommits(JSON.parse(exported.textContent));
            return;
        }

        // The server sends an event on connect and whenever commits change.
        const events = new EventSource('/api/events');
        events.onmessage = () => this.refresh();
        events.onerror = () => this.showStatus('Disconnected from git-timeline server. Reconnecting...');
    }

    async refresh() {
        try {
            const response = await fetch('/api/commits');
            if (!response.ok) {
                throw new Error(await response.text());
            }
            this.showCommits(await response.json());
        } catch (error) {
            console.error('Error loading commits:', error);
            this.showStatus(`Error loading commits: ${error.message}`);
        }
    }

    showCommits(commits) {
        this.commits = commits || [];
        this.showStatus('');
        this.populateFilters();
        this.applyFilters();
    }

    showStatus(text) {
        const status = document.getElementById('loading');
        status.textContent = text;
        status.style.display = text ? '' : 'none';
    }

    setupEventListeners() {
        document.getElementById('author-filter').addEventListener('change', () => this.applyFilters());
        document.getElementById('repo-filter').addEventListener('change', () => this.applyFilters());
        document.getElementById('date-from').addEventListener('change', () => this.applyFilters());
        document.getElementById('date-to').addEventListener('change', () => this.applyFilters());
        document.getElementById('search').addEventListener('input', () => this.applyFilters());
    }

    populateFilters() {
        const authors = [...new Set(this.commits.map(c => `${c.author} <${c.email}>`))].sort();
        this.setOptions(document.getElementById('author-filter'), authors);

        const repos = [...new Set(this.commits.map(c => c.repo))].sort();
        this.setOptions(document.getElementById('repo-filter'), repos);
    }

    setOptions(select, values) {
        const selected = select.value;
        select.length = 1;
        values.forEach(value => select.add(new Option(value, value)));
        select.value = values.includes(selected) ? selected : '';
    }

    applyFilters() {
        const authorFilter = document.getElementById('author-filter').value;
        const repoFilter = document.getElementById('repo-filter').value;
        const dateFrom = document.getElementById('date-from').value;
        const dateTo = document.getElementById('date-to').value;
        const searchQuery = document.getElementById('search').value.toLowerCase();

        this.filteredCommits = this.commits.filter(commit => {
            if (authorFilter) {
                const commitAuthor = `${commit.author} <${commit.email}>`;
                if (commitAuthor !== authorFilter) {
                    return false;
                }
            }

            if (repoFilter && commit.repo !== repoFilter) {
                return false;
            }

            const commitDate = new Date(commit.date);

            if (dateFrom) {
                const fromDate = new Date(dateFrom);
                if (commitDate < fromDate) return false;
            }

            if (dateTo) {
                const toDate = new Date(dateTo);
                if (commitDate > toDate) return false;
            }

            if (searchQuery) {
                const searchableText = [
                    commit.message,
                    commit.author,
                    commit.hash,
                    ...commit.files
                ].join(' ').toLowerCase();

                if (!searchableText.includes(searchQuery)) {
                    return false;
                }
            }

            return true;
        });

        this.filteredCommits.sort((a, b) => new Date(b.date) - new Date(a.date));
        this.renderTimeline();
    }

    getAuthorColor(author) {
        if (!this.authorColors.has(author)) {
            const colors = [
                '#007bff', '#28a745', '#dc3545', '#ffc107', '#17a2b8',
                '#6f42c1', '#e83e8c', '#fd7e14', '#20c997', '#6c757d'
            ];
            const colorIndex = this.authorColors.size % colors.length;
            this.authorColors.set(author, colors[colorIndex]);
        }
        return this.authorColors.get(author);
    }

    renderTimeline() {
        this.renderTimelineWithCommits(this.filteredCommits);
    }

    renderTimelineWithCommits(commits) {
        const timeline = document.getElementById('timeline');

        if (commits.length === 0) {
            timeline.innerHTML = '<div style="text-align: center; padding: 2rem; color: #6c757d;">No commits found matching your filters.</div>';
            return;
        }

        timeline.innerHTML = commits.map(commit => this.renderCommit(commit)).join('');

        document.querySelectorAll('.commit-header').forEach((header, i) => {
            const filesDiv = header.parentElement.querySelector('.commit-files');
            const key = `${commits[i].repo} ${commits[i].hash}`;
            filesDiv.classList.toggle('expanded', this.expanded.has(key));
            header.addEventListener('click', () => {
                if (filesDiv.classList.toggle('expanded')) {
                    this.expanded.add(key);
                } else {
                    this.expanded.delete(key);
                }
            });
        });
    }

    renderCommit(commit) {
        const authorColor = this.getAuthorColor(commit.author);
        const date = new Date(commit.date);
        const relativeTime = this.getRelativeTime(date);
        const shortHash = commit.hash.substring(0, 8);

        return `
            <div class="commit">
                <div class="commit-header" style="border-left-color: ${authorColor}">
                    <div class="commit-meta">
                        <div class="commit-info">
                            <div class="commit-hash">${shortHash}</div>
                            <div class="commit-message">${this.escapeHtml(commit.message)}</div>
                            <div class="commit-author">${this.escapeHtml(commit.author)}</div>
                        </div>
                        <div style="display: flex; flex-direction: column; align-items: flex-end; gap: 0.5rem;">
                            <div class="commit-date">${relativeTime}</div>
                            <div class="commit-repo">${this.escapeHtml(commit.repo)}</div>
                        </div>
                    </div>
                </div>
                <div class="commit-files">
                    <div class="files-header">${(commit.files || []).length} file(s) changed:</div>
                    <div class="file-list">
                        ${(commit.files || []).map(file =>
                            `<div class="file-item">${this.escapeHtml(file)}</div>`
                        ).join('')}
                    </div>
                </div>
            </div>
        `;
    }

    getRelativeTime(date) {
        const now = new Date();
        const diff = now - date;

        const minutes = Math.floor(diff / (1000 * 60));
        const hours = Math.floor(diff / (1000 * 60 * 60));
        const days = Math.floor(diff / (1000 * 60 * 60 * 24));

        if (minutes < 60) {
            return `${minutes} minute${minutes !== 1 ? 's' : ''} ago`;
        } else if (hours < 24) {
            return `${hours} hour${hours !== 1 ? 's' : ''} ago`;
        } else if (days < 30) {
            return `${days} day${days !== 1 ? 's' : ''} ago`;
        } else {
            return date.toLocaleDateString();
        }
    }

    escapeHtml(text) {
        const div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML;
    }
}

document.addEventListener('DOMContentLoaded', () => {
    new GitOops();
});