export type AccessList = {
  restricted: boolean;
  roleIds: string[];
  teamIds: string[];
};

export const openAccess: AccessList = {
  restricted: false,
  roleIds: [],
  teamIds: [],
};
