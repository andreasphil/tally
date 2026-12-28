import { BaseElement } from "../../common/baseElement.js";
import { alert, confirm } from "../../common/cap.js";

export class CounterView extends BaseElement {
  static tag = "x-counterview";

  get #countInput() {
    const input = this.querySelector("input[name=count]");
    if (!(input instanceof HTMLInputElement)) throw new Error("missing count input");
    return input;
  }

  connected() {
    this.addEventListener("command", this, { signal: this.signal });
  }

  /** @param {Event} event */
  handleEvent(event) {
    if (!(event instanceof CommandEvent)) return;

    switch (event.command) {
      case "--increment":
        this.#countInput.stepUp();
        break;
      case "--decrement":
        this.#countInput.stepDown();
        break;
      case "--delete":
        this.#delete();
        break;
    }
  }

  async #delete() {
    const shouldDelete = await confirm("Delete this counter and its history?");
    if (!shouldDelete) return;

    try {
      const response = await fetch(window.location.pathname, { method: "DELETE" });
      if (!response.ok) throw new Error(`unexpected status ${response.status}`);
      window.location.replace("/counters/");
    } catch (error) {
      console.error("failed to delete counter", error);
      await alert("The counter could not be deleted. Please reload the page and try again.");
    }
  }
}
