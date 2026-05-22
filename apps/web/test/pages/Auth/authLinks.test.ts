import { describe, expect, it } from "vitest";

import { authPath } from "@src/pages/Auth/authLinks";

describe("authPath", () => {
  it("preserves return and invite context across auth pages", () => {
    const searchParams = new URLSearchParams({
      returnTo: "/account/team?inviteToken=abc",
      inviteToken: "abc",
    });

    expect(authPath("/signup", searchParams)).toBe(
      "/signup?returnTo=%2Faccount%2Fteam%3FinviteToken%3Dabc&inviteToken=abc"
    );
    expect(authPath("/login", searchParams)).toBe(
      "/login?returnTo=%2Faccount%2Fteam%3FinviteToken%3Dabc&inviteToken=abc"
    );
  });

  it("omits empty auth query params", () => {
    expect(authPath("/signup", new URLSearchParams())).toBe("/signup");
  });
});
