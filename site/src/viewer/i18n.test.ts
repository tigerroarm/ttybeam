import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  detectViewerLocale,
  staticChineseViewerText,
  viewerText,
} from "./i18n";

describe("viewer locale", () => {
  it("lets an explicit query parameter win", () => {
    expect(detectViewerLocale("?lang=en", ["zh-CN"])).toBe("en");
    expect(detectViewerLocale("?lang=zh", ["en-US"])).toBe("zh-CN");
    expect(detectViewerLocale("?lang=zh-Hans", [])).toBe("zh-CN");
  });

  it("uses Chinese for a Chinese browser and English otherwise", () => {
    expect(detectViewerLocale("", ["zh-Hans-CN", "en"])).toBe("zh-CN");
    expect(detectViewerLocale("", ["fr-FR", "en-US"])).toBe("en");
    expect(detectViewerLocale("", [])).toBe("en");
  });

  it("selects the matching copy", () => {
    expect(viewerText("en", "New terminal", "新终端")).toBe("New terminal");
    expect(viewerText("zh-CN", "New terminal", "新终端")).toBe("新终端");
  });

  it("translates every static key used by the viewer page", () => {
    const html = readFileSync(
      fileURLToPath(new URL("../../t/index.html", import.meta.url)),
      "utf8",
    );
    const keys = new Set(
      [...html.matchAll(/data-i18n(?:-aria-label|-title|-placeholder)?="([^"]+)"/g)].map(
        (match) => match[1],
      ),
    );

    for (const key of keys) {
      expect(staticChineseViewerText(key), key).toBeTruthy();
    }
    expect(staticChineseViewerText("caption.main")).toBe(
      "终端还在原电脑跑，这里能直接操作。",
    );
  });
});
