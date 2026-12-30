import {AccessCache} from './access.ts';
import {channelAt, type AppState, type Location} from './state.ts';

const LOCKED = 'data-mp-locked';
const NOTICE = 'mp-notice';

// Replaces the composer with a notice in channels where the user cannot post. Mattermost has no
// plugin API for this, so it works on the page itself. If the markup changes in a future version
// the composer stays visible and the server still rejects the post.
export class ComposerGuard {
    private scheduled = false;
    private current: Partial<Record<Location, string>> = {};
    private readonly observer = new MutationObserver(() => this.schedule());

    constructor(private readonly getState: () => AppState, private readonly access: AccessCache) {}

    start() {
        this.observer.observe(document.body, {childList: true, subtree: true});
        this.schedule();
    }

    stop() {
        this.observer.disconnect();
        document.querySelectorAll(`[${LOCKED}]`).forEach((el) => this.apply(el, ''));
    }

    schedule = () => {
        if (!this.scheduled) {
            this.scheduled = true;
            requestAnimationFrame(() => {
                this.scheduled = false;
                this.sync();
            });
        }
    };

    // True when every composer on the page is locked.
    allLocked(): string {
        const locations = this.composers().map(([, location]) => this.access.peek(channelAt(this.getState(), location)));
        return locations.length > 0 && locations.every((a) => a && !a.allowed) ? locations[0]!.message : '';
    }

    private composers(): Array<[Element, Location]> {
        const found: Array<[Element, Location]> = [];
        const center = document.getElementById('post-create');
        if (center?.querySelector('form')) {
            found.push([center, 'center']);
        }
        document.querySelectorAll('[data-testid="comment-create"]').forEach((el) => {
            found.push([el, el.closest('.ThreadPane') ? 'threads' : 'sidebar']);
        });
        return found;
    }

    private sync() {
        const open = new Set<Location>();
        for (const [el, location] of this.composers()) {
            open.add(location);
            const channelId = channelAt(this.getState(), location);
            if (!channelId) {
                this.apply(el, '');
                continue;
            }
            // Ask again on each visit, as a role change does not announce itself.
            if (this.current[location] !== channelId || !this.access.peek(channelId)) {
                this.current[location] = channelId;
                this.access.refresh(channelId).then(this.schedule);
            }
            const access = this.access.peek(channelId);
            this.apply(el, access && !access.allowed ? access.message : '');
        }
        for (const location of ['center', 'sidebar', 'threads'] as const) {
            if (!open.has(location)) {
                delete this.current[location];
            }
        }
    }

    private apply(el: Element, message: string) {
        const notice = el.querySelector(`:scope > .${NOTICE}`);
        if (!message) {
            notice?.remove();
            el.removeAttribute(LOCKED);
            return;
        }
        el.setAttribute(LOCKED, '');
        if (!notice) {
            const added = document.createElement('div');
            added.className = NOTICE;
            added.setAttribute('role', 'status');
            added.textContent = message;
            el.append(added);
        } else if (notice.textContent !== message) {
            notice.textContent = message;
        }
    }
}
