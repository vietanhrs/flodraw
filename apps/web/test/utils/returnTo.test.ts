import { describe, expect, it } from "vitest";

import { absoluteReturnTo, safeReturnTo } from "@src/utils/returnTo";

describe("returnTo helpers", () => {
  it("preserves internal paths with query strings and hashes", () => {
    expect(safeReturnTo("/account/team?inviteToken=abc#incoming")).toBe(
      "/account/team?inviteToken=abc#incoming"
    );
  });

  it("rejects external and login return targets", () => {
    expect(safeReturnTo("https://evil.test/account/team")).toBe("/pages");
    expect(safeReturnTo("/login?returnTo=/account/team")).toBe("/pages");
  });

  it("builds same-origin absolute return URLs for OAuth start", () => {
    expect(absoluteReturnTo("/account/team?inviteToken=abc")).toBe(
      "http://localhost:3000/account/team?inviteToken=abc"
    );
  });
});
