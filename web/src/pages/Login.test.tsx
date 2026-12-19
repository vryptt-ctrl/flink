import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { axe } from "jest-axe";
import Login from "./Login";
import { getMe } from "@/lib/api";

vi.mock("@/lib/api", () => ({
  getMe: vi.fn(),
  login: vi.fn(),
}));

const getMeMock = vi.mocked(getMe);

function renderLogin() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <Login />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("Login", () => {
  beforeEach(() => {
    getMeMock.mockReset();
    getMeMock.mockResolvedValue({ user: null, csrfToken: "token", setupRequired: false });
  });

  it("renders an accessible sign-in form", async () => {
    const { container } = renderLogin();
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    expect(await axe(container)).toHaveNoViolations();
  });
});
