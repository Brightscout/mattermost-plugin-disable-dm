import type {Access, AuditPage, Channel, ChannelPage, MemberAction, Mode, Policy, Settings, User} from './types.ts';

export const PLUGIN_ID = 'com.bitit.member-permissions';

const root = () => ((window as {basename?: string}).basename || '').replace(/\/$/, '');

async function request<T>(url: string, method = 'GET', body?: unknown): Promise<T> {
    const headers: Record<string, string> = {'X-Requested-With': 'XMLHttpRequest'};
    if (method !== 'GET') {
        headers['Content-Type'] = 'application/json';
        headers['X-CSRF-Token'] = document.cookie.match(/(?:^|;\s*)MMCSRF=([^;]*)/)?.[1] ?? '';
    }
    const response = await fetch(root() + url, {
        method,
        headers,
        credentials: 'same-origin',
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    const data = await response.json().catch(() => null);
    if (!response.ok) {
        throw new Error(data?.error || data?.message || `Request failed (${response.status})`);
    }
    return data as T;
}

const plugin = <T>(path: string, method?: string, body?: unknown) => request<T>(`/plugins/${PLUGIN_ID}/api/v1/${path}`, method, body);
const server = <T>(path: string, method?: string, body?: unknown) => request<T>(`/api/v4/${path}`, method, body);

export const myChannel = (id: string) => plugin<Access>(`me/channels/${id}`);
export const myRecipient = (id: string) => plugin<Access>(`me/users/${id}`);

export const admin = {
    policy: () => plugin<Policy>('admin/policy'),
    saveSettings: (s: Settings) => plugin<Policy>('admin/settings', 'PUT', s),
    setDM: (userIds: string[], allow: boolean) => plugin<Policy>('admin/users/dm', 'POST', {userIds, allow}),
    setMode: (channelIds: string[], mode: Mode) => plugin<Policy>('admin/channels/mode', 'POST', {channelIds, mode}),
    setMembers: (channelIds: string[], userIds: string[], action: MemberAction) =>
        plugin<Policy>('admin/channels/members', 'POST', {channelIds, userIds, action}),
    reset: (channelIds: string[]) => plugin<Policy>('admin/channels/reset', 'POST', {channelIds}),
    counts: (channelIds: string[]) => plugin<Record<string, number>>('admin/channels/counts', 'POST', {channelIds}),
    audit: (page: number) => plugin<AuditPage>(`admin/audit?page=${page}&per_page=50`),
    import: (policy: unknown) => plugin<Policy>('admin/import', 'POST', policy),
};

// These use Mattermost's own API, so they only return what the administrator may see.
export const directory = {
    users: (page: number, perPage: number) => server<User[]>(`users?page=${page}&per_page=${perPage}`),
    userTotal: () => server<{total_users_count: number}>('users/stats').then((s) => s.total_users_count),
    searchUsers: (term: string) => server<User[]>('users/search', 'POST', {term, allow_inactive: true, limit: 100}),
    usersByIds: (ids: string[]) => server<User[]>('users/ids', 'POST', ids),
    channelMembers: (channelId: string, page: number, perPage: number) =>
        server<User[]>(`users?in_channel=${channelId}&page=${page}&per_page=${perPage}`),
    searchChannelMembers: (channelId: string, term: string) =>
        server<User[]>('users/search', 'POST', {term, in_channel_id: channelId, limit: 100}),
    channels: (term: string, page: number, perPage: number) => (term ?
        server<ChannelPage>('channels/search', 'POST', {term, public: true, private: true, page, per_page: perPage}) :
        server<ChannelPage>(`channels?page=${page}&per_page=${perPage}&include_total_count=true`)),
    channel: (id: string) => server<Channel>(`channels/${id}`),
};
