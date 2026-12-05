import { el } from "./dom.js";
import { renderMarkdown } from "./markdown.js";

// Render the answer like other replies. Google's supplied suggestion markup
// stays in its own script-free document.
export function googleSearchAnswer(answer) {
  const node = el("div", { class: "google-search-answer" }, el("div", { class: "said said-markdown" }, renderMarkdown(answer.text)));
  for (const source of answer.sources || []) {
    node.append(el("a", { class: "source", href: source.url, target: "_blank", rel: "noopener noreferrer", text: source.label || source.url }));
  }
  if (answer.suggestions) {
    const frame = el("iframe", { class: "google-search-suggestions", i18nTitle: "Google の検索候補",
      sandbox: "allow-same-origin allow-popups allow-popups-to-escape-sandbox", referrerpolicy: "no-referrer" });
    frame.addEventListener("load", () => {
      const body = frame.contentDocument?.body;
      if (body) frame.style.height = Math.max(60, body.scrollHeight) + "px";
    });
    frame.srcdoc = '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; img-src https: data:; base-uri \'none\'; form-action \'none\'"><base target="_blank"><body style="margin:0">' + answer.suggestions;
    node.append(frame);
  }
  return node;
}
