import React, {useState} from 'react';

import {admin, directory} from '../client.ts';
import type {Policy} from '../types.ts';

import {Button, fullName, PAGE_SIZE, Pager, role, Search, useDebounced, useLoad, useNames, useSelection, type TabProps} from './shared.tsx';

const channelsWhere = (policy: Policy, list: 'restrictedUserIds' | 'allowedUserIds', userId: string) =>
    Object.keys(policy.channelPolicies).filter((id) => policy.channelPolicies[id][list].includes(userId));

export function UsersTab({policy, run, busy, fail}: TabProps) {
    const [term, setTerm] = useState('');
    const [page, setPage] = useState(0);
    const query = useDebounced(term.trim());
    const users = useLoad(() => (query ? directory.searchUsers(query) : directory.users(page, PAGE_SIZE)), [query, page], fail);
    const total = useLoad(() => directory.userTotal(), [], fail);
    const {selected, clear, box, all} = useSelection([query, page]);

    const rows = (users ?? []).map((u) => ({
        user: u,
        restricted: channelsWhere(policy, 'restrictedUserIds', u.id),
        authorized: channelsWhere(policy, 'allowedUserIds', u.id),
    }));
    const name = useNames([], rows.flatMap((r) => [...r.restricted, ...r.authorized]));

    const set = async (ids: string[], allow: boolean) => {
        if (await run(() => admin.setDM(ids, allow), allow ? 'Direct messages allowed.' : 'Direct message permission removed.')) {
            clear();
        }
    };

    return (
        <div>
            <div className='mp-bar'>
                <Search value={term} onChange={(v) => (setTerm(v), setPage(0))} label='Search users'/>
                <span className='mp-muted'>{query ? 'Up to 100 matches' : total !== null && `${total} users`}</span>
                <span className='mp-grow'/>
                <span>{`${selected.length} selected`}</span>
                <Button disabled={busy || !selected.length} onClick={() => set(selected, true)}>{'Allow direct messages'}</Button>
                <Button disabled={busy || !selected.length} onClick={() => set(selected, false)}>{'Remove permission'}</Button>
            </div>
            <div className='mp-scroll'>
                <table className='mp-table'>
                    <thead>
                        <tr>
                            <th>{all(rows.map((r) => r.user.id))}</th>
                            <th>{'Username'}</th>
                            <th>{'Full name'}</th>
                            <th>{'Role'}</th>
                            <th>{'Status'}</th>
                            <th>{'Allow Member Direct Messages'}</th>
                            <th>{'Restricted in'}</th>
                            <th>{'Authorized in'}</th>
                        </tr>
                    </thead>
                    <tbody>
                        {rows.map(({user, restricted, authorized}) => (
                            <tr key={user.id}>
                                <td>{box(user.id, user.username)}</td>
                                <td>{`@${user.username}`}</td>
                                <td>{fullName(user)}</td>
                                <td>{role(user)}</td>
                                <td>{user.delete_at ? 'Deactivated' : 'Active'}</td>
                                <td>
                                    {role(user) === 'System Admin' ? <span className='mp-muted'>{'Always allowed'}</span> : (
                                        <input
                                            type='checkbox'
                                            aria-label={`Allow Member Direct Messages for ${user.username}`}
                                            disabled={busy}
                                            checked={policy.dmPolicy.privilegedUserIds.includes(user.id)}
                                            onChange={(e) => set([user.id], e.target.checked)}
                                        />
                                    )}
                                </td>
                                <td>{restricted.map(name).join(', ')}</td>
                                <td>{authorized.map(name).join(', ')}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
            {users?.length === 0 && <p>{'No users found.'}</p>}
            {!query && <Pager page={page} hasMore={users?.length === PAGE_SIZE} onPage={setPage}/>}
        </div>
    );
}
