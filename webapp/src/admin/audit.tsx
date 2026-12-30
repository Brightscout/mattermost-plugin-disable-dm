import React, {useState} from 'react';

import {admin} from '../client.ts';

import {Pager, useLoad, useNames, type TabProps} from './shared.tsx';

const ACTIONS: Record<string, string> = {
    'setting.changed': 'Setting changed',
    'user.dm_permission': 'Direct message permission',
    'channel.mode': 'Channel posting mode',
    'channel.member': 'Channel member permission',
    'channel.reset': 'Channel defaults restored',
    'policy.import': 'Configuration imported',
};

export function AuditTab({policy, fail}: TabProps) {
    const [page, setPage] = useState(0);
    const data = useLoad(() => admin.audit(page), [page, policy.revision], fail);
    const records = data?.records ?? [];
    const present = (ids: Array<string | undefined>) => [...new Set(ids.filter((id): id is string => Boolean(id)))];
    const name = useNames(present(records.flatMap((r) => [r.adminUserId, r.targetUserId])), present(records.map((r) => r.targetChannelId)));

    if (!data) {
        return <p>{'Loading…'}</p>;
    }
    if (!records.length && page === 0) {
        return <p>{'No permission changes recorded yet.'}</p>;
    }
    return (
        <div>
            <div className='mp-scroll'>
                <table className='mp-table'>
                    <thead>
                        <tr>
                            <th>{'Time'}</th>
                            <th>{'Administrator'}</th>
                            <th>{'Action'}</th>
                            <th>{'User'}</th>
                            <th>{'Channel'}</th>
                            <th>{'Before'}</th>
                            <th>{'After'}</th>
                        </tr>
                    </thead>
                    <tbody>
                        {records.map((r) => (
                            <tr key={r.id}>
                                <td>{new Date(r.timestamp).toLocaleString()}</td>
                                <td title={r.adminUserId}>{name(r.adminUserId)}</td>
                                <td>{ACTIONS[r.action] ?? r.action}</td>
                                <td title={r.targetUserId}>{r.targetUserId && name(r.targetUserId)}</td>
                                <td title={r.targetChannelId}>{r.targetChannelId && name(r.targetChannelId)}</td>
                                <td className='mp-break'>{r.previous}</td>
                                <td className='mp-break'>{r.updated}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
            <Pager page={page} hasMore={data.hasMore} onPage={setPage}/>
        </div>
    );
}
