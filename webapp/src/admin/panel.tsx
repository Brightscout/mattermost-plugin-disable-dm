import React, {useCallback, useEffect, useState} from 'react';

import {admin} from '../client.ts';
import type {Policy} from '../types.ts';

import {AuditTab} from './audit.tsx';
import {ChannelsTab} from './channels.tsx';
import {GeneralTab} from './general.tsx';
import {UsersTab} from './users.tsx';

const TABS = {General: GeneralTab, Users: UsersTab, Channels: ChannelsTab, 'Audit log': AuditTab};
type TabName = keyof typeof TABS;

export function AdminPanel() {
    const [tab, setTab] = useState<TabName>('General');
    const [policy, setPolicy] = useState<Policy | null>(null);
    const [busy, setBusy] = useState(false);
    const [notice, setNotice] = useState<{error: boolean; text: string} | null>(null);

    const fail = useCallback((e: unknown) => setNotice({error: true, text: e instanceof Error ? e.message : String(e)}), []);
    const load = useCallback(() => admin.policy().then(setPolicy, fail), [fail]);
    useEffect(() => {
        load();
    }, [load]);

    const run = async (action: () => Promise<Policy>, done: string) => {
        setBusy(true);
        setNotice(null);
        try {
            setPolicy(await action());
            setNotice({error: false, text: done});
            return true;
        } catch (e) {
            fail(e);
            return false;
        } finally {
            setBusy(false);
        }
    };

    const Tab = TABS[tab];
    return (
        <div className='mp-admin'>
            <div className='mp-tabs' role='tablist'>
                {(Object.keys(TABS) as TabName[]).map((name) => (
                    <button
                        key={name}
                        type='button'
                        role='tab'
                        aria-selected={name === tab}
                        onClick={() => {
                            setTab(name);
                            setNotice(null);
                            load();
                        }}
                    >{name}</button>
                ))}
            </div>
            {notice && <p className={notice.error ? 'mp-error' : 'mp-ok'} role='status'>{notice.text}</p>}
            {policy ? <Tab policy={policy} run={run} busy={busy} fail={fail}/> : !notice && <p>{'Loading…'}</p>}
            {!policy && notice && <GeneralTab policy={null} run={run} busy={busy} fail={fail}/>}
        </div>
    );
}
