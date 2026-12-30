import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { SchemeSwitch } from "@app/components/SchemeSwitch";

afterEach(() => {
  localStorage.clear();
  delete document.documentElement.dataset.scheme;
});

describe("the scheme switch", () => {
  it("follows the system until a scheme is chosen, and keeps the one chosen", () => {
    render(<SchemeSwitch />);
    const group = screen.getByRole("group", { name: "Color scheme" });
    const pressed = () =>
      [...group.querySelectorAll("[aria-pressed=true]")].map((b) =>
        b.getAttribute("aria-label"),
      );
    expect(pressed()).toEqual(["System"]);

    fireEvent.click(screen.getByRole("button", { name: "Dark" }));
    expect(document.documentElement.dataset.scheme).toBe("dark");
    expect(localStorage.getItem("scheme")).toBe("dark");
    expect(pressed()).toEqual(["Dark"]);

    fireEvent.click(screen.getByRole("button", { name: "System" }));
    expect(document.documentElement.dataset.scheme).toBeUndefined();
    expect(localStorage.getItem("scheme")).toBeNull();
  });

  it("moves to the next scheme from the one icon a phone shows", () => {
    localStorage.setItem("scheme", "light");
    render(<SchemeSwitch />);
    fireEvent.click(
      screen.getByRole("button", {
        name: "Color scheme: Light. Switch to Dark",
      }),
    );
    expect(document.documentElement.dataset.scheme).toBe("dark");
  });
});
