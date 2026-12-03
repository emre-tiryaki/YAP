import { BrowserRouter, Routes, Route, Navigate, Outlet, useLocation } from "react-router"
import WorkspaceRedirect from "./pages/WorkspaceRedirect";
import { useCurrentWorkspace } from "./hooks/useCurrentWorkspace";
import { useWorkspaceId } from "./hooks/useWorkspaceId";
import { writeLastWorkspace } from "./util/lastWorkspace";
import WorkspaceHomePage from "./pages/WorkspaceHomePage"
import NotFoundPage from "./pages/NotFoundPage";
import ProjectDetailPage from "./pages/ProjectDetailPage";
import PlanDetailPage from "./pages/PlanDetailPage";
import AssistantPage from "./pages/AssistantPage";
import ResourcesPage from "./pages/ResourcesPage";
import TaskPage from "./pages/TaskPage";
import ProjectsPage from "./pages/ProjectsPage";
import UpcomingTasksPage from "./pages/UpcomingTasksPage";
import { useEffect } from "react";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { CommandPalette } from "./components/CommandPalette";
import { GlobalShortcuts } from "./components/GlobalShortcuts";
import { SettingsModal } from "./components/SettingsModal";
import { ShortcutsDialog } from "./components/ShortcutsDialog";
import { Sidebar } from "./components/SideBar";
import { closeSettings, useSettingsDialog } from "./hooks/useSettingsDialog";
import { OfflineBanner } from "./components/OfflineBanner";
import { useServerEvents } from "./hooks/useServerEvents";
import { NotificationCenter } from "./components/NotificationCenter";
import { usePreferences } from "./hooks/usePreferences";
import { useTheme } from "./hooks/useTheme";

// Shared shell: a grey canvas with the sidebar on it and the page in a
// rounded frame. The sidebar stays mounted across navigations; the frame
// (`app-frame`) turns translucent over a background picture.
function AppLayout() {
    const { pathname } = useLocation();
    const settingsSection = useSettingsDialog();
    const workspaceId = useWorkspaceId();
    useEffect(() => writeLastWorkspace(workspaceId), [workspaceId]);
    useServerEvents();
    return (
        <div className="app-canvas flex h-screen gap-2 p-2">
            <Sidebar />
            <div className="app-frame flex min-w-0 flex-1 flex-col overflow-hidden rounded-lg border border-line bg-surface-1">
                <OfflineBanner />
                <ErrorBoundary key={pathname}>
                    <Outlet />
                </ErrorBoundary>
            </div>
            <NotificationCenter />
            <GlobalShortcuts />
            <CommandPalette />
            <ShortcutsDialog />
            <SettingsModal
                isOpen={settingsSection !== null}
                initialSection={settingsSection ?? undefined}
                onClose={closeSettings}
            />
        </div>
    );
}

// Resources and the AI assistant exist in personal workspaces only.
function PersonalOnly() {
    const { isTeam } = useCurrentWorkspace();
    return isTeam ? <NotFoundPage /> : <Outlet />;
}

function App() {
    const { language } = usePreferences();
    useEffect(() => {
        document.documentElement.lang = language;
    }, [language]);
    useTheme();

  return (
      <BrowserRouter>
          <Routes>
              <Route path="/" element={<WorkspaceRedirect />} />
              {["/home", "/projects/*", "/tasks", "/assistant/*", "/resources/*"].map((path) => (
                  <Route key={path} path={path} element={<WorkspaceRedirect />} />
              ))}
              <Route path="/w/:workspaceId" element={<AppLayout />}>
                  <Route index element={<Navigate to="home" replace />} />
                  <Route path="home" element={<WorkspaceHomePage />} />
                  <Route path="projects" element={<ProjectsPage />} />
                  <Route path="tasks" element={<UpcomingTasksPage />} />
                  <Route path="projects/:projectId" element={<ProjectDetailPage />} />
                  <Route path="projects/:projectId/plans/:planId" element={<PlanDetailPage />} />
                  <Route path="projects/:projectId/plans/:planId/tasks/:taskId" element={<TaskPage />} />
                  <Route element={<PersonalOnly />}>
                  <Route path="assistant" element={<AssistantPage />} />
                  <Route path="assistant/:chatId" element={<AssistantPage />} />
                  <Route path="resources" element={<ResourcesPage />} />
                  <Route path="resources/trash" element={<ResourcesPage view="trash" />} />
                  <Route path="resources/:resourceId" element={<ResourcesPage />} />
                  </Route>
              </Route>
              <Route path="*" element={<NotFoundPage />} />
          </Routes>
      </BrowserRouter>
  );
}

export default App
