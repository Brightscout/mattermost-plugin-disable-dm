import React, {useEffect, useRef, useState} from 'react';

import {myRecipient} from './client.ts';
import type {User} from './types.ts';

// Shown in the profile popover. Hides "Message" for people the user cannot message.
export function PopoverGuard({user}: {user: User}) {
    const ref = useRef<HTMLDivElement>(null);
    const [message, setMessage] = useState('');

    useEffect(() => {
        let active = true;
        myRecipient(user.id).then((access) => active && setMessage(access.message), () => {});
        return () => {
            active = false;
        };
    }, [user.id]);

    useEffect(() => {
        const popover = ref.current?.closest('.user-profile-popover_container');
        popover?.toggleAttribute('data-mp-no-dm', Boolean(message));
        return () => popover?.removeAttribute('data-mp-no-dm');
    }, [message]);

    return <div ref={ref}>{message && <p className='mp-popover-note'>{message}</p>}</div>;
}
