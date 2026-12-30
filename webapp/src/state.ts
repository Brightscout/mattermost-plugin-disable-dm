// The parts of the Mattermost web app's state that this plugin reads.
export type AppState = {
    entities?: {
        channels?: {currentChannelId?: string};
        teams?: {currentTeamId?: string};
        posts?: {posts?: Record<string, {channel_id: string} | undefined>};
    };
    views?: {
        rhs?: {selectedPostId?: string; selectedChannelId?: string};
        threads?: {selectedThreadIdInTeam?: Record<string, string | null | undefined>};
    };
};

// A composer is in the center channel, in the right sidebar's thread, or in the Threads view.
export type Location = 'center' | 'sidebar' | 'threads';

export function channelAt(state: AppState, location: Location): string {
    const posts = state.entities?.posts?.posts ?? {};
    if (location === 'center') {
        return state.entities?.channels?.currentChannelId ?? '';
    }
    if (location === 'sidebar') {
        const {selectedPostId = '', selectedChannelId = ''} = state.views?.rhs ?? {};
        return posts[selectedPostId]?.channel_id ?? selectedChannelId;
    }
    const thread = state.views?.threads?.selectedThreadIdInTeam?.[state.entities?.teams?.currentTeamId ?? ''];
    return posts[thread ?? '']?.channel_id ?? '';
}
