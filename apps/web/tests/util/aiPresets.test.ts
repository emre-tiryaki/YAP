import { describe, expect, it } from "vitest";
import { aiPresetOrder, aiPresets } from "../../src/util/aiPresets";

describe("aiPresets", () => {
    it("lists every preset exactly once in the order", () => {
        expect([...aiPresetOrder].sort()).toEqual(Object.keys(aiPresets).sort());
        expect(new Set(aiPresetOrder).size).toBe(aiPresetOrder.length);
    });
    it("local servers need no key and have no key page", () => {
        for (const id of ["ollama", "lmstudio", "llamacpp"] as const) {
            expect(aiPresets[id]).toMatchObject({ local: true, keyRequired: false });
            expect(aiPresets[id].keyUrl).toBeUndefined();
            expect(aiPresets[id].baseUrl).toMatch(/^http:\/\/localhost:\d+\/v1$/);
        }
    });
    it("hosted APIs need a key and say where to get it", () => {
        for (const id of ["openai", "anthropic", "gemini", "openrouter", "groq", "mistral"] as const) {
            expect(aiPresets[id]).toMatchObject({ local: false, keyRequired: true });
            expect(aiPresets[id].keyUrl).toMatch(/^https:\/\//);
            expect(aiPresets[id].baseUrl).toMatch(/^https:\/\//);
        }
    });
    it("only anthropic uses the anthropic protocol; custom has no URL", () => {
        expect(aiPresets.anthropic.provider).toBe("anthropic");
        expect(aiPresets.openai.provider).toBe("openai_compatible");
        expect(aiPresets.custom.baseUrl).toBe("");
    });
});
