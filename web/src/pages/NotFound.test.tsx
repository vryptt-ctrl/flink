import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { axe } from "jest-axe";
import NotFound from "./NotFound";

describe("NotFound", () => {
  it("renders an accessible page", async () => {
    const { container } = render(
      <MemoryRouter>
        <NotFound />
      </MemoryRouter>,
    );
    expect(await axe(container)).toHaveNoViolations();
  });
});
