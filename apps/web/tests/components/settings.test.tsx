import { screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import en from "../../src/i18n/en.json";
import tr from "../../src/i18n/tr.json";
import { mockFetch } from "../support/fetch";
import { renderWithProviders } from "../support/render";
import { getPreferences, updatePreferences } from "../../src/hooks/usePreferences";
import { SettingsGeneral } from "../../src/components/SettingsGeneral";

const settingsDto = {
    autosave_enabled: true, autosave_delay_ms: 1000, hide_done: false, done_to_bottom: false,
    status_names: { todo: "Todo", in_progress: "Doing", done: "Done" },
    notifications: { due_soon: true, reminder: "1d", overdue: true, comments: false, sound: false },
    repositories_auto_update: true, ai_instructions: "",
};

beforeEach(() => {
    mockFetch({ body: settingsDto });
    updatePreferences({ language: "en", weekStart: "monday", dateFormat: "dmy", timeFormat: "24h" });
});

describe("SettingsGeneral", () => {
    it("switches the week start and stores it", async () => {
        const { user } = renderWithProviders(<SettingsGeneral />);
        const group = screen.getByRole("radiogroup", { name: en["settings.general.weekStart"] });
        await user.click(within(group).getByRole("radio", { name: en["settings.general.weekStart.sunday"] }));
        expect(getPreferences().weekStart).toBe("sunday");
        expect(JSON.parse(localStorage.getItem("yap.preferences") ?? "{}").weekStart).toBe("sunday");
    });

    it("switches the interface language live", async () => {
        const { user } = renderWithProviders(<SettingsGeneral />);
        expect(screen.getByText(en["settings.general.language"])).toBeInTheDocument();
        await user.click(screen.getByRole("button", { name: en["settings.general.language"] }));
        await user.click(await screen.findByRole("option", { name: "Türkçe" }));
        expect(getPreferences().language).toBe("tr");
        expect(await screen.findByText((tr as Record<string, string>)["settings.general.language"])).toBeInTheDocument();
    });
});
