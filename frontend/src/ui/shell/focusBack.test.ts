import { afterEach, describe, expect, it, vi } from "vitest";
import { session } from "../editorSession.svelte";
import { focusBack, focusInto } from "./focusBack";

afterEach(() => {
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

describe("focusBack (E2E4g)", () => {
  it("E2E4g-5u with an overlay open, the focus goes back into it, not to the covered text", () => {
    document.body.innerHTML =
      '<aside class="overlay"><div role="tablist"><button role="tab" aria-selected="false">A</button>' +
      '<button role="tab" aria-selected="true" id="on">B</button></div><button>x</button></aside>';
    const text = vi.spyOn(session, "focus");
    focusBack();
    expect(document.activeElement?.id).toBe("on");
    expect(text).not.toHaveBeenCalled();
  });

  it("E2E4g-6u with no overlay, or one with nothing to focus, the focus goes back to the text", () => {
    const text = vi.spyOn(session, "focus");
    document.body.innerHTML = '<aside class="side"><button>x</button></aside>';
    focusBack();
    document.body.innerHTML = '<aside class="overlay"><p>empty</p></aside>';
    focusBack();
    expect(text).toHaveBeenCalledTimes(2);
  });

  it("E2E4g-7u focusInto takes the selected tab first, else the first enabled control", () => {
    document.body.innerHTML =
      '<aside id="s"><button disabled>off</button><input id="field" /><button>later</button></aside>';
    const side = document.getElementById("s") as HTMLElement;
    expect(focusInto(side)).toBe(true);
    expect(document.activeElement?.id).toBe("field");
  });
});
