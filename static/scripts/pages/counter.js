import { alert, confirm } from "../../common/cap.js";
import { BaseElement } from "../lib/baseElement.js";

export class CounterView extends BaseElement {
  static tag = "x-counterview";

  connected() {
    this.addEventListener("click", this, { signal: this.signal });
  }

  /** @param {Event} event */
  handleEvent(event) {
    switch (event.type) {
      case "click":
        this.#handleClick(event);
        break;
    }
  }

  /** @param {Event} event */
  #handleClick(event) {
    if (!(event.target instanceof Element)) return;

    const button = event.target.closest("button");

    switch (button?.dataset.action) {
      case "increment":
        this.#countInput.stepUp();
        break;
      case "decrement":
        this.#countInput.stepDown();
        break;
      case "delete":
        this.#delete();
        break;
    }
  }

  async #delete() {
    if (!(await confirm("Delete this counter and its history?"))) return;

    try {
      const response = await fetch(window.location.pathname, { method: "DELETE" });
      if (!response.ok) throw new Error(`unexpected status ${response.status}`);
      window.location.replace("/counters/");
    } catch (error) {
      console.error("failed to delete counter", error);
      await alert("The counter could not be deleted. Please reload the page and try again.");
    }
  }

  get #countInput() {
    const input = this.querySelector("input[name=count]");
    if (!(input instanceof HTMLInputElement)) throw new Error("missing count input");
    return input;
  }
}
