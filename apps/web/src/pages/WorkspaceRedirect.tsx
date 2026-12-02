import { useQuery } from "@tanstack/react-query";
import { Navigate, useLocation } from "react-router";
import { listWorkspaces } from "../api/client";
import { pickWorkspace, readLastWorkspace } from "../util/lastWorkspace";
import NotFoundPage from "./NotFoundPage";

// "/" and the old paths without a workspace: send them to the last used
// workspace (or the personal one), keeping the rest of the path.
export default function WorkspaceRedirect() {
  const { pathname, search } = useLocation();
  const workspaces = useQuery({
    queryKey: ["workspaces"],
    queryFn: listWorkspaces,
  });
  if (workspaces.isError) return <NotFoundPage />;
  if (!workspaces.data) return null;
  const target = pickWorkspace(workspaces.data, readLastWorkspace());
  if (!target) return <NotFoundPage />;
  const rest = pathname === "/" ? "/home" : pathname;
  return <Navigate to={`/w/${target.id}${rest}${search}`} replace />;
}
