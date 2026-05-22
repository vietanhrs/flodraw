import { describe, expect, it } from "vitest";

import {
  collaborationUrlForPage,
  decodeBase64,
  encodeBase64,
} from "@src/services/realtime";

describe("realtime helpers", () => {
  it("round-trips binary CRDT updates through base64 payloads", () => {
    const update = new Uint8Array([0, 1, 2, 127, 128, 255]);

    expect(Array.from(decodeBase64(encodeBase64(update)))).toEqual(
      Array.from(update)
    );
  });

  it("builds websocket URLs for page collaboration endpoint", () => {
    expect(collaborationUrlForPage("page 1")).toBe(
      "ws://localhost:3000/v1/pages/page%201/collaboration"
    );
  });
});
