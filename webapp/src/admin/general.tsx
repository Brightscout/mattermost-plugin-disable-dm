import React, {useState} from 'react';

import {admin} from '../client.ts';
import type {Policy, Settings} from '../types.ts';

import {Button, type TabProps} from './shared.tsx';

const SWITCHES: Array<[keyof Settings, string, string]> = [
    ['enabled', 'Enforce permissions', 'Turn off to suspend every rule below without losing its configuration.'],
    ['restrictMemberDMs', 'Restrict direct messages between members', 'Members can only message System Admins and members who have Allow Member Direct Messages.'],
    ['restrictGroupMessages', 'Restrict group messages', 'Blocks group messages with two or more members who cannot message each other privately.'],
    ['restrictChannelPosting', 'Enforce restricted members', 'Applies to channels in Restricted members mode.'],
    ['readOnlyChannels', 'Enforce read-only channels', 'Applies to channels in Read-only mode.'],
    ['auditLog', 'Audit log', 'Records permission changes made here.'],
];

// policy is null when the stored policy cannot be read. Importing a backup is then the way out.
export function GeneralTab({policy, run, busy, fail}: Omit<TabProps, 'policy'> & {policy: Policy | null}) {
    const [pending, setPending] = useState<{name: string; data: unknown} | null>(null);

    const download = () => {
        const url = URL.createObjectURL(new Blob([JSON.stringify(policy, null, 2)], {type: 'application/json'}));
        const link = document.createElement('a');
        link.href = url;
        link.download = `member-permissions-${new Date().toISOString().slice(0, 10)}.json`;
        link.click();
        URL.revokeObjectURL(url);
    };

    const choose = async (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        e.target.value = '';
        if (file) {
            try {
                setPending({name: file.name, data: JSON.parse(await file.text())});
            } catch {
                fail(new Error(`${file.name} is not a valid JSON file.`));
            }
        }
    };

    return (
        <div>
            {policy && <p className='mp-muted'>{'Changes on these tabs apply immediately. The Save button below is not needed.'}</p>}
            {policy && SWITCHES.map(([key, title, help]) => (
                <label key={key} className='mp-setting'>
                    <input
                        type='checkbox'
                        disabled={busy}
                        checked={policy.settings[key]}
                        onChange={(e) => run(() => admin.saveSettings({...policy.settings, [key]: e.target.checked}), 'Setting saved.')}
                    />
                    <span><strong>{title}</strong><span className='mp-muted'>{help}</span></span>
                </label>
            ))}
            <div className='mp-panel'>
                <h3>{'Backup'}</h3>
                <p className='mp-muted'>{'Exports settings, permissions and channel modes. The audit log is not included. Importing replaces the current configuration.'}</p>
                <div className='mp-bar'>
                    {policy && <Button onClick={download}>{'Export'}</Button>}
                    <label className='btn btn-sm btn-tertiary'>
                        {'Choose file to import'}
                        <input type='file' accept='application/json,.json' hidden={true} onChange={choose}/>
                    </label>
                </div>
                {pending && (
                    <div className='mp-bar'>
                        <span>{`Replace the current configuration with ${pending.name}?`}</span>
                        <Button
                            danger={true}
                            disabled={busy}
                            onClick={async () => {
                                await run(() => admin.import(pending.data), 'Configuration imported.');
                                setPending(null);
                            }}
                        >{'Replace'}</Button>
                        <Button onClick={() => setPending(null)}>{'Cancel'}</Button>
                    </div>
                )}
            </div>
        </div>
    );
}
