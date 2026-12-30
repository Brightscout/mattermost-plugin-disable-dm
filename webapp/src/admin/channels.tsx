import React, {useEffect, useState} from 'react';

import {admin, directory} from '../client.ts';
import type {Channel, ChannelPolicy, MemberAction, Mode} from '../types.ts';

import {Button, fullName, PAGE_SIZE, Pager, role, Search, useDebounced, useLoad, useNames, useSelection, type TabProps} from './shared.tsx';

const MODES: Record<Mode, string> = {normal: 'Normal', restricted_members: 'Restricted members', read_only: 'Read-only'};
const DEFAULT: ChannelPolicy = {mode: 'normal', restrictedUserIds: [], allowedUserIds: []};

export function ChannelsTab(props: TabProps) {
    const {policy, run, busy, fail} = props;
    const [term, setTerm] = useState('');
    const [page, setPage] = useState(0);
    const [open, setOpen] = useState<Channel | null>(null);
    const query = useDebounced(term.trim());
    const result = useLoad(() => directory.channels(query, page, PAGE_SIZE), [query, page], fail);
    const channels = result?.channels ?? [];
    const ids = channels.map((c) => c.id);
    const counts = useLoad(() => (ids.length ? admin.counts(ids) : Promise.resolve({} as Record<string, number>)), [ids.join()], fail);
    const {selected, clear, box, all} = useSelection([query, page]);
    const [bulkMode, setBulkMode] = useState<Mode>('read_only');

    const modeSelect = (value: Mode, onChange: (mode: Mode) => void, label: string) => (
        <select aria-label={label} disabled={busy} value={value} onChange={(e) => onChange(e.target.value as Mode)}>
            {Object.entries(MODES).map(([mode, text]) => <option key={mode} value={mode}>{text}</option>)}
        </select>
    );

    return (
        <div>
            <div className='mp-bar'>
                <Search value={term} onChange={(v) => (setTerm(v), setPage(0))} label='Search channels'/>
                <span className='mp-muted'>{result && `${result.total_count} channels`}</span>
                <span className='mp-grow'/>
                <span>{`${selected.length} selected`}</span>
                {modeSelect(bulkMode, setBulkMode, 'Mode for selected channels')}
                <Button
                    disabled={busy || !selected.length}
                    onClick={async () => (await run(() => admin.setMode(selected, bulkMode), 'Posting mode changed.')) && clear()}
                >{'Set mode'}</Button>
                <Button
                    disabled={busy || !selected.length}
                    onClick={async () => (await run(() => admin.reset(selected), 'Defaults restored.')) && clear()}
                >{'Restore defaults'}</Button>
            </div>
            <div className='mp-scroll'>
                <table className='mp-table'>
                    <thead>
                        <tr>
                            <th>{all(ids)}</th>
                            <th>{'Channel'}</th>
                            <th>{'Team'}</th>
                            <th>{'Type'}</th>
                            <th>{'Members'}</th>
                            <th>{'Posting mode'}</th>
                            <th>{'Restricted'}</th>
                            <th>{'Authorized'}</th>
                            <th/>
                        </tr>
                    </thead>
                    <tbody>
                        {channels.map((c) => {
                            const p = policy.channelPolicies[c.id] ?? DEFAULT;
                            return (
                                <tr key={c.id}>
                                    <td>{box(c.id, c.display_name)}</td>
                                    <td>{c.display_name}</td>
                                    <td>{c.team_display_name}</td>
                                    <td>{c.type === 'P' ? 'Private' : 'Public'}</td>
                                    <td>{counts?.[c.id] ?? ''}</td>
                                    <td>{modeSelect(p.mode, (mode) => run(() => admin.setMode([c.id], mode), 'Posting mode changed.'), `Posting mode for ${c.display_name}`)}</td>
                                    <td>{p.restrictedUserIds.length}</td>
                                    <td>{p.allowedUserIds.length}</td>
                                    <td><Button onClick={() => setOpen(c)} aria-label={`Manage members of ${c.display_name}`}>{'Members'}</Button></td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            </div>
            {result && !channels.length && <p>{'No channels found.'}</p>}
            <Pager page={page} hasMore={(page + 1) * PAGE_SIZE < (result?.total_count ?? 0)} onPage={setPage}/>
            {open && <ChannelMembers key={open.id} channel={open} onClose={() => setOpen(null)} {...props}/>}
        </div>
    );
}

function ChannelMembers({channel, onClose, policy, run, busy, fail}: TabProps & {channel: Channel; onClose: () => void}) {
    const p = policy.channelPolicies[channel.id] ?? DEFAULT;
    const [term, setTerm] = useState('');
    const [page, setPage] = useState(0);
    const query = useDebounced(term.trim());
    const users = useLoad(
        () => (query ? directory.searchChannelMembers(channel.id, query) : directory.channelMembers(channel.id, page, PAGE_SIZE)),
        [query, page],
        fail,
    );
    const name = useNames([...p.restrictedUserIds, ...p.allowedUserIds], []);
    const {selected, clear, box, all} = useSelection([query, page]);
    const [panel, setPanel] = useState<HTMLElement | null>(null);
    useEffect(() => {
        panel?.scrollIntoView({block: 'nearest'});
    }, [panel]);

    const act = (userIds: string[], action: MemberAction, done: string) => run(() => admin.setMembers([channel.id], userIds, action), done);
    const list = (title: string, ids: string[], action: MemberAction, inUse: boolean) => (
        <div>
            <strong>{`${title} (${ids.length})`}</strong>
            {!inUse && ids.length > 0 && <span className='mp-muted'>{' Not used in the current mode'}</span>}
            <ul className='mp-chips'>
                {ids.map((id) => (
                    <li key={id}>
                        {name(id)}
                        <button type='button' disabled={busy} aria-label={`Remove ${name(id)}`} onClick={() => act([id], action, 'Removed.')}>{'×'}</button>
                    </li>
                ))}
            </ul>
        </div>
    );

    return (
        <section className='mp-panel' ref={setPanel} aria-label={`Members of ${channel.display_name}`}>
            <div className='mp-bar'>
                <h3>{`${channel.display_name}: ${MODES[p.mode]}`}</h3>
                <span className='mp-grow'/>
                <Button onClick={onClose}>{'Close'}</Button>
            </div>
            {list('Restricted from posting', p.restrictedUserIds, 'unrestrict', p.mode === 'restricted_members')}
            {list('Authorized to post when read-only', p.allowedUserIds, 'unauthorize', p.mode === 'read_only')}
            <div className='mp-bar'>
                <Search value={term} onChange={(v) => (setTerm(v), setPage(0))} label='Search channel members'/>
                <span className='mp-grow'/>
                <span>{`${selected.length} selected`}</span>
                <Button
                    disabled={busy || !selected.length}
                    onClick={async () => (await act(selected, 'restrict', 'Members restricted.')) && clear()}
                >{'Restrict'}</Button>
                <Button
                    disabled={busy || !selected.length}
                    onClick={async () => (await act(selected, 'authorize', 'Members authorized.')) && clear()}
                >{'Authorize'}</Button>
            </div>
            {p.mode === 'normal' && <p className='mp-muted'>{'Restricting a member switches this channel to Restricted members mode.'}</p>}
            <table className='mp-table'>
                <thead>
                    <tr>
                        <th>{all((users ?? []).map((u) => u.id))}</th>
                        <th>{'Username'}</th>
                        <th>{'Full name'}</th>
                        <th>{'Role'}</th>
                        <th>{'Can post now'}</th>
                    </tr>
                </thead>
                <tbody>
                    {(users ?? []).map((u) => {
                        const blocked = role(u) !== 'System Admin' && (
                            (p.mode === 'restricted_members' && policy.settings.restrictChannelPosting && p.restrictedUserIds.includes(u.id)) ||
                            (p.mode === 'read_only' && policy.settings.readOnlyChannels && !p.allowedUserIds.includes(u.id))
                        );
                        return (
                            <tr key={u.id}>
                                <td>{box(u.id, u.username)}</td>
                                <td>{`@${u.username}`}</td>
                                <td>{fullName(u)}</td>
                                <td>{role(u)}</td>
                                <td>{blocked && policy.settings.enabled ? 'No' : 'Yes'}</td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
            {!query && <Pager page={page} hasMore={users?.length === PAGE_SIZE} onPage={setPage}/>}
        </section>
    );
}
