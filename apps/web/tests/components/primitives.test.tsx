import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { Button } from "../../src/components/Button";
import { ConfirmDialog } from "../../src/components/ConfirmDialog";
import { Dialog } from "../../src/components/Dialog";
import { Tabs } from "../../src/components/Tabs";
import { Toggle } from "../../src/components/Toggle";
import en from "../../src/i18n/en.json";

describe("Button", () => {
    it("defaults to type=button and fires onClick", async () => {
        const onClick = vi.fn();
        render(<Button onClick={onClick}>Save</Button>);
        const button = screen.getByRole("button", { name: "Save" });
        expect(button).toHaveAttribute("type", "button");
        await userEvent.click(button);
        expect(onClick).toHaveBeenCalledOnce();
    });

    it("is disabled while loading and ignores clicks", async () => {
        const onClick = vi.fn();
        render(<Button loading onClick={onClick}>Save</Button>);
        const button = screen.getByRole("button", { name: "Save" });
        expect(button).toBeDisabled();
        await userEvent.click(button);
        expect(onClick).not.toHaveBeenCalled();
    });

    it("renders the leading icon unless loading", () => {
        const Icon = () => <svg data-testid="icon" />;
        const { rerender } = render(<Button leadingIcon={Icon}>Go</Button>);
        expect(screen.getByTestId("icon")).toBeInTheDocument();
        rerender(<Button leadingIcon={Icon} loading>Go</Button>);
        expect(screen.queryByTestId("icon")).not.toBeInTheDocument();
    });
});

describe("Toggle", () => {
    it("reflects and flips its state", async () => {
        const onChange = vi.fn();
        const { rerender } = render(<Toggle label="Sound" checked={false} onChange={onChange} />);
        const toggle = screen.getByRole("switch", { name: "Sound" });
        expect(toggle).toHaveAttribute("aria-checked", "false");
        await userEvent.click(toggle);
        expect(onChange).toHaveBeenLastCalledWith(true);
        rerender(<Toggle label="Sound" checked onChange={onChange} />);
        expect(toggle).toHaveAttribute("aria-checked", "true");
        await userEvent.click(toggle);
        expect(onChange).toHaveBeenLastCalledWith(false);
    });
});

describe("Tabs", () => {
    function Harness() {
        const [value, setValue] = useState<"a" | "b">("a");
        return (
            <Tabs
                value={value}
                onChange={setValue}
                tabs={[
                    { id: "a", label: "First" },
                    { id: "b", label: "Second" },
                ]}
            />
        );
    }

    it("marks the selected tab and switches on click", async () => {
        render(<Harness />);
        expect(screen.getByRole("tab", { name: "First" })).toHaveAttribute("aria-selected", "true");
        await userEvent.click(screen.getByRole("tab", { name: "Second" }));
        expect(screen.getByRole("tab", { name: "Second" })).toHaveAttribute("aria-selected", "true");
        expect(screen.getByRole("tab", { name: "First" })).toHaveAttribute("aria-selected", "false");
    });
});

describe("Dialog", () => {
    it("renders nothing while closed", () => {
        render(<Dialog open={false} onClose={() => {}} title="T">body</Dialog>);
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("is a labelled modal dialog with body and footer", () => {
        render(
            <Dialog open onClose={() => {}} title="Title" footer={<button>Done</button>}>
                body
            </Dialog>,
        );
        const dialog = screen.getByRole("dialog", { name: "Title" });
        expect(dialog).toHaveAttribute("aria-modal", "true");
        expect(dialog).toHaveTextContent("body");
        expect(screen.getByRole("button", { name: "Done" })).toBeInTheDocument();
    });

    it("closes on Escape, the close button and a backdrop click, but not an inner click", async () => {
        const onClose = vi.fn();
        render(<Dialog open onClose={onClose} title="Title">body</Dialog>);
        const dialog = screen.getByRole("dialog");
        await userEvent.click(screen.getByText("body"));
        expect(onClose).not.toHaveBeenCalled();
        await userEvent.keyboard("{Escape}");
        expect(onClose).toHaveBeenCalledTimes(1);
        await userEvent.click(screen.getByRole("button", { name: en["common.close"] }));
        expect(onClose).toHaveBeenCalledTimes(2);
        await userEvent.click(dialog.parentElement as HTMLElement);
        expect(onClose).toHaveBeenCalledTimes(3);
    });
});

describe("ConfirmDialog", () => {
    const base = { isOpen: true, title: "Delete?", message: "Sure?", confirmLabel: "Delete" };

    it("confirms and cancels", async () => {
        const onConfirm = vi.fn();
        const onClose = vi.fn();
        render(<ConfirmDialog {...base} onConfirm={onConfirm} onClose={onClose} />);
        expect(screen.getByText("Sure?")).toBeInTheDocument();
        await userEvent.click(screen.getByRole("button", { name: "Delete" }));
        expect(onConfirm).toHaveBeenCalledOnce();
        await userEvent.click(screen.getByRole("button", { name: en["common.cancel"] }));
        expect(onClose).toHaveBeenCalledOnce();
    });

    it("disables confirm while pending", () => {
        render(<ConfirmDialog {...base} isPending onConfirm={() => {}} onClose={() => {}} />);
        expect(screen.getByRole("button", { name: "Delete" })).toBeDisabled();
    });

    it("shows the generic or the given error", () => {
        const { rerender } = render(<ConfirmDialog {...base} isError onConfirm={() => {}} onClose={() => {}} />);
        expect(screen.getByRole("alert")).toHaveTextContent(en["common.error"]);
        rerender(<ConfirmDialog {...base} isError errorMessage="Folder not empty" onConfirm={() => {}} onClose={() => {}} />);
        expect(screen.getByRole("alert")).toHaveTextContent("Folder not empty");
    });
});
