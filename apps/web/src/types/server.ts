export type ServerInfo = {
  configured: boolean;
  serverUrl: string;
  loggedIn: boolean;
  email: string;
  needsResolve: boolean;
};

export type LoginResult = { needsResolve: boolean; backupPath: string };

export type Device = {
  id: string;
  name: string;
  lastUsedAt: Date | null;
  current: boolean;
};

// Overall state; "off" means no account on this device.
export type SyncState = "off" | "logged_out" | "offline" | "syncing" | "ok";

export type RejectedRow = { table: string; reason: string; at: string };

export type SyncStatus = {
  state: SyncState;
  workspaces: {
    workspaceId: string;
    state: string;
    pending: number;
    rejected: RejectedRow[];
  }[];
};

export type Invitation = {
  id: string;
  email: string;
  roleName: string;
  expiresAt: Date;
};
