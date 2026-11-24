import { describe, expect, it } from "vitest";
import en from "../../src/i18n/en.json";
import tr from "../../src/i18n/tr.json";

const enKeys = Object.keys(en);
const trKeys = Object.keys(tr);
const placeholders = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort();

describe("translations", () => {
    it("tr.json has no keys that en.json lacks", () => {
        expect(trKeys.filter((key) => !(key in en))).toEqual([]);
    });
    it("tr.json translates every key of en.json", () => {
        expect(enKeys.filter((key) => !(key in tr))).toEqual([]);
    });
    it("has no empty strings", () => {
        for (const [key, value] of [...Object.entries(en), ...Object.entries(tr)])
            expect(value, key).not.toBe("");
    });
    it("keeps the same {placeholders} in both languages", () => {
        for (const key of enKeys) {
            const other = (tr as Record<string, string>)[key];
            if (other === undefined) continue;
            expect(placeholders(other), key).toEqual(placeholders((en as Record<string, string>)[key]));
        }
    });
});
