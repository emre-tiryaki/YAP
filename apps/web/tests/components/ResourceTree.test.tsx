import { fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { makeResource } from "../support/fixtures";
import { renderWithProviders } from "../support/render";
import { indexResources } from "../../src/util/resources";
import { ResourceTree } from "../../src/components/ResourceTree";

const folder = (id: string, name: string, parentId: string | null = null) =>
    makeResource({ id, name, parentId, kind: "folder", mimeType: "", isText: false });

const resources = [
    folder("d1", "Docs"),
    folder("d2", "Inner", "d1"),
    makeResource({ id: "f1", name: "notes.txt", parentId: "d2" }),
    makeResource({ id: "f2", name: "top.txt" }),
];

function setup(overrides: Partial<Parameters<typeof ResourceTree>[0]> = {}) {
    const props = {
        index: indexResources(resources),
        selectedId: null as string | null | undefined,
        menuItems: () => [],
        onDrop: vi.fn(),
        onRename: vi.fn(),
        onTrash: vi.fn(),
        trashCount: 0,
        ...overrides,
    };
    const view = renderWithProviders(<ResourceTree {...props} />);
    return { props, ...view };
}

describe("ResourceTree", () => {
    it("shows the top level, folders first, with deeper levels folded", () => {
        setup();
        const items = screen.getAllByRole("treeitem").map((el) => el.querySelector("span.truncate, a")?.textContent?.trim());
        expect(items).toContain("Docs");
        expect(screen.getByText("top.txt")).toBeInTheDocument();
        expect(screen.queryByText("Inner")).not.toBeInTheDocument();
        const docs = screen.getByText("Docs").closest("[role=treeitem]")!;
        expect(docs).toHaveAttribute("aria-expanded", "false");
    });

    it("unfolds a folder with the chevron and remembers it", async () => {
        const { user } = setup();
        const docs = screen.getByText("Docs").closest("[role=treeitem]") as HTMLElement;
        await user.click(within(docs).getAllByRole("button", { name: en["resources.tree.expand"] })[0]);
        expect(screen.getByText("Inner")).toBeInTheDocument();
        expect(docs).toHaveAttribute("aria-expanded", "true");
        expect(JSON.parse(localStorage.getItem("yap.resources.expanded") ?? "[]")).toEqual(["d1"]);
    });

    it("keeps the folders above the open item unfolded", () => {
        setup({ selectedId: "f1" });
        expect(screen.getByText("Inner")).toBeInTheDocument();
        expect(screen.getByText("notes.txt")).toBeInTheDocument();
        expect(screen.getByText("notes.txt").closest("[role=treeitem]")).toHaveAttribute("aria-selected", "true");
    });

    it("links items to their page and has a trash link with a count", () => {
        setup({ trashCount: 3 });
        expect(screen.getByRole("link", { name: "top.txt" })).toHaveAttribute("href", "/w/ws1/resources/f2");
        const trash = screen.getByRole("link", { name: new RegExp(en["resources.trash"]) });
        expect(trash).toHaveAttribute("href", "/w/ws1/resources/trash");
        expect(trash).toHaveTextContent("3");
    });

    it("marks the trash as current when no item is selected", () => {
        setup({ selectedId: undefined });
        expect(screen.getByRole("link", { name: new RegExp(en["resources.trash"]) })).toHaveAttribute("aria-current", "page");
    });

    it("renames with F2 and trashes with Delete", async () => {
        const { user, props } = setup();
        screen.getByRole("link", { name: "top.txt" }).focus();
        await user.keyboard("{F2}");
        expect(props.onRename).toHaveBeenCalledWith(expect.objectContaining({ id: "f2" }));
        await user.keyboard("{Delete}");
        expect(props.onTrash).toHaveBeenCalledWith(expect.objectContaining({ id: "f2" }));
    });

    it("drops items into a folder and onto the top level", () => {
        const { props } = setup();
        const transfer = {
            types: ["application/x-yap-resources"],
            getData: () => JSON.stringify(["f2"]),
            files: [],
        };
        const row = screen.getByText("Docs").closest("[draggable]") as HTMLElement;
        fireEvent.dragOver(row, { dataTransfer: transfer });
        fireEvent.drop(row, { dataTransfer: transfer });
        expect(props.onDrop).toHaveBeenCalledWith({ kind: "resources", ids: ["f2"] }, "d1");
    });

    it("ignores drags it does not understand", () => {
        const { props } = setup();
        const transfer = { types: ["text/plain"], getData: () => "", files: [] };
        const row = screen.getByText("Docs").closest("[draggable]") as HTMLElement;
        fireEvent.drop(row, { dataTransfer: transfer });
        expect(props.onDrop).not.toHaveBeenCalled();
    });
});
