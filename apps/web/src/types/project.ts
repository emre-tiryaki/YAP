export type Project = {
  id: string;
  name: string;
  description: string;
  // A single emoji, or "" for none.
  icon: string;
  // The project code of task keys, e.g. "ABC" in ABC-12.
  identifier: string;
  // Only listed roles and teams can see a restricted project.
  restricted: boolean;
  taskCount: number;
  // Tasks that are finished.
  doneTaskCount: number;
};

import type { AccessList } from "./access"

export type CreateProjectInput = {
  name: string
  description: string
  icon: string
  // Team workspaces only.
  access?: AccessList
}

export type UpdateProjectInput = {
  name?: string
  description?: string
  // "" removes the icon.
  icon?: string
  // 2 to 5 letters or digits, starting with a letter.
  identifier?: string
}
