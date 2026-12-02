import { useNavigate } from "react-router";
import { openPalette } from "../hooks/useCommandPalette";
import { openSettings } from "../hooks/useSettingsDialog";
import { openShortcutsDialog } from "../hooks/useShortcutsDialog";
import { useKeySequence, useShortcut } from "../hooks/useShortcut";
import { useWorkspaceId } from "../hooks/useWorkspaceId";

// Registers the app-wide shortcuts; renders nothing. Mounted once in the shell.
export function GlobalShortcuts() {
    const ws = useWorkspaceId();
    const navigate = useNavigate();

    useShortcut({ key: "k", mod: true }, () => openPalette());
    useShortcut({ key: "/", mod: true }, openShortcutsDialog);
    useShortcut({ key: ",", mod: true }, () => openSettings("general"));

    useKeySequence(["g", "h"], () => void navigate(`/w/${ws}/home`));
    useKeySequence(["g", "t"], () => void navigate(`/w/${ws}/tasks`));
    useKeySequence(["g", "p"], () => void navigate(`/w/${ws}/projects`));
    useKeySequence(["g", "r"], () => void navigate(`/w/${ws}/resources`));
    useKeySequence(["g", "s"], () => openSettings("general"));

    return null;
}
