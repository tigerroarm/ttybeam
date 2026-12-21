import { describe, expect, it } from "vitest";
import { parsePastedShareLink } from "./share-link";

const origin = "https://viewer.example";
const room = "A".repeat(16);
const secret = "B".repeat(43);

describe("paste the original share link", () => {
  it("keeps a read-only share read-only without exposing the fragment or arbitrary query parameters", () => {
    const result = parsePastedShareLink(`  ${origin}/t/${room}?unused=1#k=${secret}  `, origin);
    expect(result).toEqual({
      ok: true, pathname: `/t/${room}`, search: "",
      session: {roomId:room, outSecret:secret, inSecret:undefined, mode:"read"},
    });
  });

  it("keeps Wave embed and language when recovering a pasted link", () => {
    const result = parsePastedShareLink(
      `${origin}/t/${room}?embed=wave&lang=zh-CN&unused=1#k=${secret}&i=${secret}`,
      origin,
    );
    expect(result).toMatchObject({
      ok: true,
      pathname: `/t/${room}`,
      search: "?embed=wave&lang=zh-CN",
    });
  });

  it("does not redirect or turn pasted text into a share without a key", () => {
    expect(parsePastedShareLink(`https://other.example/t/${room}#k=${secret}`, origin))
      .toEqual({ok:false,error:"different_viewer"});
    expect(parsePastedShareLink(`${origin}/t/${room}`, origin))
      .toEqual({ok:false,error:"invalid"});
  });
});
