import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createMutationCache } from "../../src/util/serverError";
import type { ReactElement, ReactNode } from "react";
import { MemoryRouter, Route, Routes } from "react-router";

type Options = { route?: string };

export const TEST_WORKSPACE = "ws1";

// Renders with a fresh query client (no retries) and an in-memory router
// inside the /w/:workspaceId route, like the app. The providers stay in
// place on `rerender`.
export function renderWithProviders(
  ui: ReactElement,
  { route = `/w/${TEST_WORKSPACE}/home` }: Options = {},
) {
  const queryClient = new QueryClient({
    mutationCache: createMutationCache(),
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  function Wrapper({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[route]}>
          <Routes>
            <Route path="/w/:workspaceId/*" element={children} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );
  }
  const result = render(ui, { wrapper: Wrapper });
  return { ...result, queryClient, user: userEvent.setup() };
}
