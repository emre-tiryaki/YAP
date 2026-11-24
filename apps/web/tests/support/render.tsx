import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactElement } from "react";
import { MemoryRouter } from "react-router";

type Options = { route?: string };

// Renders with a fresh query client (no retries) and an in-memory router.
export function renderWithProviders(ui: ReactElement, { route = "/" }: Options = {}) {
    const queryClient = new QueryClient({
        defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    });
    const result = render(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={[route]}>{ui}</MemoryRouter>
        </QueryClientProvider>,
    );
    return { ...result, queryClient, user: userEvent.setup() };
}
