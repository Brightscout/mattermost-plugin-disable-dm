import React, {useCallback, useEffect, useRef, useState} from 'react';

import {directory} from '../client.ts';
import type {Policy, User} from '../types.ts';

export const PAGE_SIZE = 50;

export type TabProps = {
    policy: Policy;

    // Runs a change, shows its outcome and updates the policy. Resolves to true if it worked.
    run: (action: () => Promise<Policy>, done: string) => Promise<boolean>;
    busy: boolean;
    fail: (error: unknown) => void;
};

export const fullName = (u: User) => `${u.first_name} ${u.last_name}`.trim();

export function role(u: User): string {
    const roles = u.roles.split(' ');
    if (roles.includes('system_admin')) {
        return 'System Admin';
    }
    if (u.is_bot) {
        return 'Bot';
    }
    return roles.includes('system_guest') ? 'Guest' : 'Member';
}

// Delays a search until typing pauses.
export function useDebounced(value: string): string {
    const [settled, setSettled] = useState(value);
    useEffect(() => {
        const timer = setTimeout(() => setSettled(value), 300);
        return () => clearTimeout(timer);
    }, [value]);
    return settled;
}

// Loads data whenever the inputs change, ignoring answers that arrive out of order.
export function useLoad<T>(load: () => Promise<T>, inputs: unknown[], fail: (error: unknown) => void): T | null {
    const [data, setData] = useState<T | null>(null);
    useEffect(() => {
        let active = true;
        load().then((d) => active && setData(d), (e) => active && fail(e));
        return () => {
            active = false;
        };
    }, inputs);
    return data;
}

// Looks up display names for IDs. Unknown IDs, such as deleted users, are shown as they are.
export function useNames(userIds: string[], channelIds: string[]) {
    const [names, setNames] = useState<Record<string, string>>({});
    const asked = useRef(new Set<string>());

    useEffect(() => {
        const users = userIds.filter((id) => !asked.current.has(id));
        const channels = channelIds.filter((id) => !asked.current.has(id));
        [...users, ...channels].forEach((id) => asked.current.add(id));
        const learn = (found: Record<string, string>) => setNames((old) => ({...old, ...found}));
        for (let i = 0; i < users.length; i += 100) {
            directory.usersByIds(users.slice(i, i + 100)).then((list) => {
                learn(Object.fromEntries(list.map((u) => [u.id, `@${u.username}`])));
            }, () => {});
        }
        channels.forEach((id) => directory.channel(id).then((c) => learn({[id]: c.display_name}), () => {}));
    }, [userIds.join(), channelIds.join()]);

    return useCallback((id: string) => names[id] ?? id, [names]);
}

export function useSelection(reset: unknown[]) {
    const [selected, setSelected] = useState<string[]>([]);
    useEffect(() => setSelected([]), reset);
    return {
        selected,
        clear: () => setSelected([]),
        box: (id: string, label: string) => (
            <input
                type='checkbox'
                aria-label={`Select ${label}`}
                checked={selected.includes(id)}
                onChange={() => setSelected((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s, id]))}
            />
        ),
        all: (ids: string[]) => (
            <input
                type='checkbox'
                aria-label='Select all on this page'
                checked={ids.length > 0 && ids.every((id) => selected.includes(id))}
                onChange={(e) => setSelected(e.target.checked ? ids : [])}
            />
        ),
    };
}

export function Pager({page, hasMore, onPage}: {page: number; hasMore: boolean; onPage: (page: number) => void}) {
    return (
        <div className='mp-bar'>
            <Button disabled={page === 0} onClick={() => onPage(page - 1)}>{'Previous'}</Button>
            <span>{`Page ${page + 1}`}</span>
            <Button disabled={!hasMore} onClick={() => onPage(page + 1)}>{'Next'}</Button>
        </div>
    );
}

// The panel sits inside the System Console's form, so every button must opt out of submitting it.
export function Button({primary, danger, ...rest}: React.ButtonHTMLAttributes<HTMLButtonElement> & {primary?: boolean; danger?: boolean}) {
    const kind = (danger && 'btn-danger') || (primary && 'btn-primary') || 'btn-tertiary';
    return <button {...rest} type='button' className={`btn btn-sm ${kind}`}/>;
}

export function Search({value, onChange, label}: {value: string; onChange: (value: string) => void; label: string}) {
    return (
        <input
            type='search'
            className='form-control'
            placeholder={label}
            aria-label={label}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
        />
    );
}
