import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { renderWithProviders } from "../support/render";
import { ErrorBoundary } from "../../src/components/ErrorBoundary";

function Boom(): never {
    throw new Error("boom");
}

describe("ErrorBoundary", () => {
    it("renders its children when nothing fails", () => {
        renderWithProviders(
            <ErrorBoundary>
                <p>fine</p>
            </ErrorBoundary>,
        );
        expect(screen.getByText("fine")).toBeInTheDocument();
    });

    it("shows the fallback with a way home and logs the error", () => {
        const log = vi.spyOn(console, "error").mockImplementation(() => {});
        renderWithProviders(
            <ErrorBoundary>
                <Boom />
            </ErrorBoundary>,
        );
        expect(screen.getByText(en["error.unexpected.title"])).toBeInTheDocument();
        expect(screen.getByRole("link", { name: en["error.goHome"] })).toHaveAttribute("href", "/w/ws1/home");
        expect(screen.getByRole("button", { name: en["error.retry"] })).toBeInTheDocument();
        expect(log).toHaveBeenCalled();
    });
});
