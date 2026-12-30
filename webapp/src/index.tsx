import type React from 'react';

import {AccessCache} from './access.ts';
import {AdminPanel} from './admin/panel.tsx';
import {myChannel, PLUGIN_ID} from './client.ts';
import {ComposerGuard} from './guard.ts';
import {PopoverGuard} from './popover.tsx';
import type {AppState} from './state.ts';
import css from './styles.css';

type HookPost = {channel_id?: string};
type HookResult<T> = {post: T} | {error: {message: string}};

type Registry = {
    registerAdminConsoleCustomSetting(key: string, component: React.ComponentType<any>, options: {showTitle: boolean}): void;
    registerPopoverUserActionsComponent(component: React.ComponentType<any>): void;
    registerMessageWillBePostedHook(hook: (post: HookPost) => Promise<HookResult<HookPost>>): void;
    registerMessageWillBeUpdatedHook(hook: (post: HookPost, old?: HookPost) => Promise<HookResult<HookPost>>): void;
    registerFilesWillUploadHook(hook: (files: File[]) => {files: File[] | null; message?: string}): void;
    registerWebSocketEventHandler(event: string, handler: () => void): void;
    registerReconnectHandler(handler: () => void): void;
};
type Store = {getState(): AppState; subscribe(listener: () => void): () => void};

class Plugin {
    private cleanup: Array<() => void> = [];

    initialize(registry: Registry, store: Store) {
        const style = document.createElement('style');
        style.textContent = css;
        document.head.append(style);

        const access = new AccessCache(myChannel);
        const guard = new ComposerGuard(store.getState, access);
        guard.start();
        const unsubscribe = store.subscribe(guard.schedule);
        this.cleanup = [unsubscribe, () => guard.stop(), () => style.remove()];

        const check = async (post: HookPost, channelId = ''): Promise<HookResult<HookPost>> => {
            const result = channelId ? await access.confirm(channelId) : null;
            guard.schedule();
            return result && !result.allowed ? {error: {message: result.message}} : {post};
        };
        registry.registerMessageWillBePostedHook((post) => check(post, post.channel_id));
        registry.registerMessageWillBeUpdatedHook((post, old) => check(post, old?.channel_id ?? post.channel_id));
        registry.registerFilesWillUploadHook((files) => {
            const message = guard.allLocked();
            return message ? {files: null, message} : {files};
        });

        const refresh = () => {
            access.clear();
            guard.schedule();
        };
        registry.registerWebSocketEventHandler(`custom_${PLUGIN_ID}_policy_changed`, refresh);
        registry.registerReconnectHandler(refresh);

        registry.registerPopoverUserActionsComponent(PopoverGuard);
        registry.registerAdminConsoleCustomSetting('AdminPanel', AdminPanel, {showTitle: false});
    }

    uninitialize() {
        this.cleanup.forEach((f) => f());
    }
}

(window as unknown as {registerPlugin(id: string, plugin: Plugin): void}).registerPlugin(PLUGIN_ID, new Plugin());
