import { alert, confirm } from "../../common/cap.js";

export class CounterView extends HTMLElement {
  static define(tag = "x-counterview") {
    customElements.define(tag, this);
  }

  get #input() {
    const input = this.querySelector("input[name=count]");
    if (!(input instanceof HTMLInputElement)) throw new Error("missing count input");
    return input;
  }

  get #originalCount() {
    const input = this.querySelector("input[name=original_count]");
    if (!(input instanceof HTMLInputElement)) throw new Error("missing original count input");
    return Number(input.value);
  }

  #disconnect = new AbortController();

  get signal() {
    return this.#disconnect.signal;
  }

  connectedCallback() {
    this.addEventListener("command", this, { signal: this.signal });
    this.addEventListener("input", this, { signal: this.signal });
  }

  disconnectedCallback() {
    this.#disconnect.abort();
  }

  /** @param {Event} event */
  handleEvent(event) {
    if (event.type === "input") this.#updateToday();
    if (!(event instanceof CommandEvent)) return;

    switch (event.command) {
      case "--increment":
        this.#input.stepUp();
        this.#updateToday();
        break;
      case "--decrement":
        this.#input.stepDown();
        this.#updateToday();
        break;
      case "--delete":
        this.#delete();
        break;
    }
  }

  #updateToday() {
    const today = this.querySelector(".week li:last-child");
    if (!(today instanceof HTMLElement)) return;

    const delta = Number(today.dataset.delta) + Number(this.#input.value) - this.#originalCount;
    today.classList.toggle("tracked", delta !== 0);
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
