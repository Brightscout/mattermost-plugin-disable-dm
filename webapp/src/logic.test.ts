import assert from 'node:assert/strict';
import {test} from 'node:test';

import {AccessCache} from './access.ts';
import {channelAt} from './state.ts';

const allowed = {allowed: true, reason: '', message: ''};
const denied = {allowed: false, reason: 'read_only', message: 'no'};

test('finds the channel behind each composer', () => {
    const state = {
        entities: {
            channels: {currentChannelId: 'c1'},
            teams: {currentTeamId: 't1'},
            posts: {posts: {p2: {channel_id: 'c2'}, p3: {channel_id: 'c3'}}},
        },
        views: {
            rhs: {selectedPostId: 'p2', selectedChannelId: 'old'},
            threads: {selectedThreadIdInTeam: {t1: 'p3'}},
        },
    };
    assert.equal(channelAt(state, 'center'), 'c1');
    assert.equal(channelAt(state, 'sidebar'), 'c2');
    assert.equal(channelAt(state, 'threads'), 'c3');
    assert.equal(channelAt({views: {rhs: {selectedPostId: 'unloaded', selectedChannelId: 'c4'}}}, 'sidebar'), 'c4');
    assert.equal(channelAt({}, 'threads'), '');
});

test('asks the server once and remembers', async () => {
    let calls = 0;
    const cache = new AccessCache(async () => (calls++, allowed));
    await Promise.all([cache.get('a'), cache.get('a')]);
    await cache.get('a');
    assert.equal(calls, 1);
    cache.clear();
    await cache.get('a');
    assert.equal(calls, 2);
});

test('checks again before turning someone away', async () => {
    let answer = denied;
    const cache = new AccessCache(async () => answer);
    assert.equal((await cache.confirm('a')).allowed, false);
    answer = allowed;
    assert.equal((await cache.confirm('a')).allowed, true);
});

test('does not lock the interface when the server is unreachable', async () => {
    const cache = new AccessCache(() => Promise.reject(new Error('offline')));
    assert.equal((await cache.get('a')).allowed, true);
    assert.equal(cache.peek('a'), undefined);
});

test('ignores an answer from before a policy change', async () => {
    let finish = (_: typeof allowed) => {};
    const cache = new AccessCache(() => new Promise((resolve) => (finish = resolve)));
    const early = cache.get('a');
    cache.clear();
    finish(allowed);
    await early;
    assert.equal(cache.peek('a'), undefined);
});
