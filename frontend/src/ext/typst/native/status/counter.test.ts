import { describe, expect, it } from "vitest";
import { counterHint, counterLabel, counterSpeech } from "./counter";

describe("counterSpeech", () => {
  it("E2E4f-2u speaks at 0 to n and at n to 0, with the counter's name", () => {
    expect(counterSpeech(0, 1, "1 erreur")).toBe("1 erreur");
    expect(counterSpeech(0, 3, "3 erreurs")).toBe("3 erreurs");
    expect(counterSpeech(2, 0, "Aucun problème")).toBe("Aucun problème");
  });

  it("E2E4f-2u says nothing at n to m, at no change or at a first read", () => {
    expect(counterSpeech(1, 2, "2 erreurs")).toBeUndefined();
    expect(counterSpeech(3, 1, "1 erreur")).toBeUndefined();
    expect(counterSpeech(2, 2, "2 erreurs")).toBeUndefined();
    expect(counterSpeech(0, 0, "Aucun problème")).toBeUndefined();
    expect(counterSpeech(undefined, 2, "2 erreurs")).toBeUndefined();
    expect(counterSpeech(undefined, 0, "Aucun problème")).toBeUndefined();
  });
});

describe("counterHint", () => {
  it("E2E4f-3u the hint offers a next problem only when there is one, and names the right click", () => {
    const none = counterHint(0);
    const some = counterHint(2);
    expect(none).toBe("Aucun problème. Liste des problèmes : Maj+clic ou clic droit.");
    expect(some).toBe(
      "Problème suivant : F8 ou clic. Liste des problèmes : Maj+clic ou clic droit.",
    );
    expect(none).not.toContain("Problème suivant");
    expect(counterHint(1)).toBe(some);
  });

  it("E2E4f-3u the label drops « Problème suivant » when there is no problem", () => {
    expect(counterLabel(0, "Aucun problème")).toBe("Problèmes du document : Aucun problème");
    expect(counterLabel(2, "2 erreurs")).toBe(
      "Problèmes du document : Problème suivant, 2 erreurs",
    );
  });
});
