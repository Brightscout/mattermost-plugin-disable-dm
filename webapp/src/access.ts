import type {Access} from './types.ts';

const ALLOWED: Access = {allowed: true, reason: '', message: ''};

// Remembers what the server said about each channel until the policy changes. If the server cannot
// be asked, the answer is "allowed": this only shapes the interface, and the server has the last word.
export class AccessCache {
    private known = new Map<string, Access>();
    private pending = new Map<string, Promise<Access>>();
    private readonly load: (id: string) => Promise<Access>;

    constructor(load: (id: string) => Promise<Access>) {
        this.load = load;
    }

    peek(id: string): Access | undefined {
        return this.known.get(id);
    }

    get(id: string): Promise<Access> {
        const known = this.known.get(id);
        return known ? Promise.resolve(known) : this.refresh(id);
    }

    // Like get, but asks again before turning someone away over an old answer.
    async confirm(id: string): Promise<Access> {
        const access = await this.get(id);
        return access.allowed ? access : this.refresh(id);
    }

    refresh(id: string): Promise<Access> {
        const running = this.pending.get(id);
        if (running) {
            return running;
        }
        const request = this.load(id).then(
            (access) => {
                if (this.pending.get(id) === request) {
                    this.known.set(id, access);
                }
                return access;
            },
            () => ALLOWED,
        ).finally(() => {
            if (this.pending.get(id) === request) {
                this.pending.delete(id);
            }
        });
        this.pending.set(id, request);
        return request;
    }

    // Answers still on their way are from before the change, so they are not remembered.
    clear() {
        this.known.clear();
        this.pending.clear();
    }
}
