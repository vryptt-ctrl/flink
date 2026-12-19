import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { axe } from "jest-axe";
import { PageHeader } from "./PageHeader";

describe("PageHeader", () => {
  it("renders an accessible heading", async () => {
    const { container } = render(<PageHeader title="Users" description="Manage accounts" />);
    expect(container.querySelector("h1")?.textContent).toBe("Users");
    expect(await axe(container)).toHaveNoViolations();
  });
});
