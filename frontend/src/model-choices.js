// Keep the newest undated alias in each general-purpose model family. The
// account's catalog is authoritative; the picker can search its other IDs.
const openai = /^gpt-\d+(?:\.\d+)*-(sol|astra|luna|terra)$/;
const gemini = /^gemini-\d+(?:\.\d+)*-(carbon|neon|hydrogen|flash|flash-lite)$/;
const claude = /^claude-(opus|sonnet|haiku)-\d+(?:\.\d+)*$/;
const families = new Map([["openai", openai], ["google", gemini], ["gemini", gemini], ["anthropic", claude]]);
const numeric = new Intl.Collator("en", { numeric: true });

export function suggestedModels(provider, models, vision = false) {
  const choices = new Map();
  for (const id of [...models].sort((a, b) => numeric.compare(b, a))) {
    const [vendor, name] = provider === "openrouter" ? id.split("/") : [provider, id];
    const family = families.get(vendor)?.exec(name);
    if (family) {
      const key = vendor + "/" + family[1];
      if (!choices.has(key)) choices.set(key, id);
    }
  }
  const defaults = vision ? ["z-ai/glm-5.3-flash", "nvidia/nemotron-3.5-super-vl"] : [
    "nvidia/nemotron-3.5-lightning", "nvidia/nemotron-3-super-120b-a12b", "nvidia/nemotron-3-ultra-550b-a55b",
  ];
  return [...(provider === "openrouter" ? defaults.filter(id => models.includes(id)) : []), ...choices.values()];
}
