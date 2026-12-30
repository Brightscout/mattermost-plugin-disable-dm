export type Mode = 'normal' | 'restricted_members' | 'read_only';
export type MemberAction = 'restrict' | 'unrestrict' | 'authorize' | 'unauthorize';

export type Settings = {
    enabled: boolean;
    restrictMemberDMs: boolean;
    restrictGroupMessages: boolean;
    restrictChannelPosting: boolean;
    readOnlyChannels: boolean;
    auditLog: boolean;
};

export type ChannelPolicy = {
    mode: Mode;
    restrictedUserIds: string[];
    allowedUserIds: string[];
};

export type Policy = {
    schemaVersion: number;
    revision: number;
    settings: Settings;
    dmPolicy: {privilegedUserIds: string[]};
    channelPolicies: Record<string, ChannelPolicy>;
};

export type Access = {allowed: boolean; reason: string; message: string};

export type AuditRecord = {
    id: string;
    timestamp: number;
    adminUserId: string;
    action: string;
    targetUserId?: string;
    targetChannelId?: string;
    previous: string;
    updated: string;
};
export type AuditPage = {records: AuditRecord[]; hasMore: boolean};

export type User = {
    id: string;
    username: string;
    first_name: string;
    last_name: string;
    roles: string;
    delete_at: number;
    is_bot?: boolean;
};

export type Channel = {
    id: string;
    display_name: string;
    type: string;
    delete_at: number;
    team_display_name?: string;
};
export type ChannelPage = {channels: Channel[]; total_count: number};
