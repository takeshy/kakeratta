// Where the models run, the web search key, which tools are wired up, and how dictation is set up.
//
// None of the keys here ever reach the page: they are stored by the relay and
// come back as "set or not". A page that does not have a key cannot leak one.
import { preserveScroll, switchControl, el, clear, toast } from "./dom.js";
import { createAvatarField, userProfile } from "./avatar.js";
import { createUsage } from "./usage.js";
import { createPushSettings } from "./push.js";
import { installSettingsNode } from "./install-prompt.js";
import { createBlueskyConnection } from "./bluesky.js";
import { createMCPConnection } from "./mcp-connection.js";
import { createAlexaConnection } from "./alexa.js";
import { api } from "./api.js";
import { speechLanguageOptions } from "./speech_languages.js";
import { suggestedModels } from "./model-choices.js";
import { googleSearchAnswer } from "./google-search.js";
import { createAudioMeter } from "./meter.js";
import { getLanguage, setLanguage, t } from "./i18n.js";
import { TEXT_SIZES, getTextSize, setTextSize } from "./text-size.js";

const directProviders = [
  ["openai", "OpenAI"], ["gemini", "Gemini"],
];

export function aiConfigured(settings) {
  if (!settings) return false;
  if (settings.openRouterMode) return Boolean(settings.openRouterApiKey?.trim());
  if (settings.chatProvider) {
    const profile = settings.providerProfiles?.[settings.chatProvider];
    return Boolean(profile?.apiKey?.trim() && profile?.middleModel?.trim());
  }
  return Boolean(settings.baseUrl?.trim() && settings.lowModel?.trim() && settings.apiKey?.trim());
}

export function createSettings({ speaker, onSettings, onMCPChange, closeAccount = null, installPrompt }) {
  const view = el("div", { class: "panel-body settings-panel" });
  let settings = null;
  let setupHint = null;
  let searchControls;
  let bluesky = null;
  let openRouterModels = [];
  const directCatalogs = new Map();
  let stopMicCheck = () => {};
  let exportRow = null;
  let exporting = false;
  let exportLink = null;
  let stopExportWatch = () => {};

  async function load() {
    settings = await api.settings();
    onSettings?.(settings);
    draw();
  }

  let saving = Promise.resolve();
  function patch(change) {
    // Blurring a key field can save it just as a provider or model is selected.
    saving = saving.then(() => saveSettings(change));
    return saving;
  }

  async function saveSettings(change) {
    const next = { ...settings, ...(typeof change === "function" ? change() : change) };
    const before = settings.providerProfiles?.[settings.chatProvider];
    try {
      settings = await api.saveSettings(next);
      if (setupHint) setupHint.hidden = aiConfigured(settings);
      const after = settings.providerProfiles?.[settings.chatProvider];
      if (after?.nativeWebSearch && (Boolean(before?.apiKey) !== Boolean(after.apiKey) ||
          Boolean(before?.middleModel) !== Boolean(after.middleModel))) drawTools();
      preserveScroll(view, () => onSettings?.(settings));
      return true;
    } catch (error) {
      toast(String(error.message || error), "error");
      return false;
    }
  }

  const patchSpeech = (change) => patch({ speech: { ...settings.speech, ...change } });

  function field(label, value, onChange, { type = "text", hint = "" } = {}) {
    const input = el("input", { type, value: value ?? "" });
    input.addEventListener("change", () => void onChange(input.value.trim()));
    return el("label", { class: "field" },
      el("span", { text: t(label) }), input, hint ? el("span", { class: "hint", text: t(hint) }) : null);
  }

  function select(label, value, options, onChange, hint = "") {
    const node = el("select", {}, options.map(([id, text]) => el("option", { value: id, text: t(text), selected: id === value })));
    node.addEventListener("change", () => void onChange(node.value));
    return el("label", { class: "field" },
      el("span", { text: t(label) }), node, hint ? el("span", { class: "hint", text: t(hint) }) : null);
  }

  function modelPicker(label, value, models, onChange, emptyLabel = "") {
    const provider = settings.openRouterMode ? "openrouter" : settings.chatProvider;
    const shortlist = ids => {
      const choices = suggestedModels(provider, ids, label === "画像解析モデル");
      if (provider === "openrouter" && label === "Routerモデル") choices.unshift("~typesafe/jev-latest");
      return choices;
    };
    let selected = value || "";
    let choices = models;
    let suggested = shortlist(models);
    let showAll = false;
    const current = el("span", { class: "model-picker-current", text: selected || t(emptyLabel) });
    const search = el("input", { type: "search", i18nPlaceholder: "全モデルから検索" });
    const list = el("div", { class: "model-picker-list", role: "listbox" });
    const toggle = el("button", { type: "button", class: "chip", onclick: () => {
      showAll = !showAll;
      render();
    } });
    const details = el("details", { class: "model-picker" },
      el("summary", {}, current), search, list, toggle);
    const render = () => {
      const query = search.value.trim().toLowerCase();
      const visible = showAll || query ? choices : suggested;
      const matching = [...new Set([selected, ...visible].filter(Boolean))]
        .filter((id) => !query || id.toLowerCase().includes(query));
      toggle.hidden = Boolean(query) || !choices.some(id => id !== selected && !suggested.includes(id));
      toggle.textContent = t(showAll ? "候補を絞る" : "すべてのモデルを表示");
      toggle.setAttribute("aria-expanded", String(showAll));
      if (emptyLabel && !query && selected) matching.unshift("");
      list.replaceChildren(...matching.map((id) => el("button", {
        type: "button",
        class: id === selected ? "selected" : "",
        role: "option",
        "aria-selected": id === selected ? "true" : "false",
        text: id || t(emptyLabel),
        onclick: () => {
          selected = id;
          current.textContent = id || t(emptyLabel);
          details.open = false;
          search.value = "";
          showAll = false;
          render();
          void onChange(id);
        },
      })));
      if (!matching.length && (query || !choices.length || showAll)) list.append(el("p", { class: "hint", label: "一致するモデルがありません" }));
    };
    search.addEventListener("input", render);
    details.addEventListener("toggle", () => {
      if (details.open) {
        render();
        search.focus();
      }
    });
    render();
    const field = el("div", { class: "field" }, el("span", { text: t(label) }), details);
    field.setModels = (next) => {
      choices = next;
      suggested = shortlist(next);
      render();
    };
    return field;
  }

  function connectionCheck(saveKey, { fetchModels = () => api.models(), label = "接続確認", success = "接続できました", onModels } = {}) {
    const check = el("button", {
      class: "chip",
      label,
      onclick: async () => {
        check.disabled = true;
        check.textContent = t("接続中…");
        try {
          if (!(await saveKey())) return;
          const result = await fetchModels();
          onModels?.(result.models ?? []);
          toast(t(success));
        } catch (error) {
          toast(String(error.message || error), "error");
        } finally {
          check.disabled = false;
          check.textContent = t(label);
        }
      },
    });
    return el("div", { class: "compose-row" }, check);
  }

  // A group with many controls, or one that asks a connection about itself:
  // shut, and built the first time it is opened - which is also when the
  // external agent and Bluesky are asked about.
  function category(label, build) {
    const content = el("div", { class: "settings-category-body" });
    const group = el("details", { class: "settings-category", "data-category": label },
      el("summary", { label }), content);
    let built = false;
    const open = () => {
      if (!group.open || built) return;
      built = true;
      build(content);
    };
    group.addEventListener("toggle", open);
    view.append(group);
    return group;
  }

  function drawLegacyProvider(into) {
    const apiKey = field("APIキー", settings.apiKey, (value) => patch({ apiKey: value }), {
      type: "password",
      hint: "サーバー側にだけ保存され、指定した接続先以外へは送りません",
    });
    into.append(
      el("p", { label: "Nebius Token FactoryのNVIDIA Nemotronモデルを使います。Token FactoryのAPIキーを入力してください。" }),
      el("a", { href: "https://tokenfactory.nebius.com", target: "_blank", rel: "noopener noreferrer", text: t("APIキーを取得") }),
      el("p", { class: "hint", label: "最近の本番利用例：1日0.03〜0.46米ドル、平均を30日換算すると約5米ドル（2026年10月7〜10日・日本時間のログからの概算）。費用は投稿数、担当数、モデルや定期チェックインの利用で変わります。Web検索・外部エージェントの料金は含みません。" }),
    );
    into.append(apiKey, connectionCheck(() => patch({ apiKey: apiKey.querySelector("input").value.trim() })));
  }

  function drawDirectProvider(into, provider) {
    const profile = settings.providerProfiles?.[provider] || {};
    const save = change => patch(() => ({ providerProfiles: {
      ...settings.providerProfiles,
      [provider]: { ...settings.providerProfiles?.[provider], ...change },
    } }));
    const key = field("APIキー", profile.apiKey, apiKey => save({ apiKey }), { type: "password" });
    const decisions = { openai: "gpt-6-luna", gemini: "gemini-decision-1" }[provider];
    const pickers = [
      ["標準モデル", "middleModel"], ["Routerモデル", "routerModel"], ["Highモデル", "highModel"],
      ["Lowモデル", "lowModel"], ["画像解析モデル", "visionModel"],
    ].map(([label, slot]) => modelPicker(label, profile[slot], directCatalogs.get(provider) || [],
      value => save({ [slot]: value }), slot === "routerModel" && decisions ? `Decisions API (${decisions})` :
        slot === "middleModel" ? "モデルを選択" : "標準モデルを使う"));
    const efforts = [["low", "low"], ["medium", "medium"], ["high", "high"], ["default", "モデルの既定値"]];
    const middleEffort = select("標準モデルの推論強度", profile.middleEffort || "medium", efforts, value => save({ middleEffort: value }));
    const lowEffort = select("Lowモデルの推論強度", profile.lowEffort || "low", efforts, value => save({ lowEffort: value }));
    const saveKey = () => save({ apiKey: key.querySelector("input").value.trim() });
    const load = connectionCheck(saveKey, {
      label: "モデル一覧を取得", success: "モデル一覧を取得しました",
      fetchModels: () => api.models(provider),
      onModels: models => {
        directCatalogs.set(provider, models);
        for (const picker of pickers) picker.setModels(models);
        if (!models.length) throw new Error(t("一致するモデルがありません"));
      },
    });
    const check = connectionCheck(saveKey, {
      label: "標準モデルの接続確認", fetchModels: () => api.checkModel(provider),
    });
    into.append(key, load, el("p", { class: "hint", label: "標準モデルにはツール呼び出し対応のモデルを選んでください。画像解析には画像入力が必要です。" }),
      pickers[0], middleEffort, check, pickers[1], pickers[2], pickers[3], lowEffort, pickers[4]);
  }

  function drawAI() {
    view.append(el("h3", { label: "モデル" }));
    const editor = el("div", { class: "settings-block provider-settings" });
    const activeProvider = () => settings.openRouterMode ? "openrouter" : settings.chatProvider || "";
    const renderProvider = () => {
      editor.replaceChildren();
      if (settings.openRouterMode) editor.append(openRouterSection());
      else if (settings.chatProvider) drawDirectProvider(editor, settings.chatProvider);
      else drawLegacyProvider(editor);
    };
    const defaultLabel = settings.provider && settings.provider !== "nebius" ? settings.baseUrl : "Nebius Token Factory";
    const options = [["", defaultLabel], ["openrouter", "OpenRouter"], ...directProviders];
    const provider = select("AIプロバイダー", activeProvider(), options, async id => {
      await patch({ chatProvider: id === "openrouter" ? "" : id, openRouterMode: id === "openrouter" });
      provider.querySelector("select").value = activeProvider();
      renderProvider();
      drawTools();
    });
    renderProvider();
    setupHint = el("p", { class: "hint warn", hidden: aiConfigured(settings),
      label: "最初にAI接続を設定してください。設定が完了するまでこの画面は閉じられません。" });
    view.append(provider, setupHint, editor);
  }

  function openRouterSection() {
    const jevKey = field("OpenRouter APIキー", settings.openRouterApiKey,
      value => patch({ openRouterApiKey: value }), { type: "password" });
    const routerModels = models => ["~typesafe/jev-latest", ...models];
    const routerPicker = modelPicker("Routerモデル", settings.openRouterRouterModel || "~typesafe/jev-latest", routerModels(openRouterModels), (value) => patch({ openRouterRouterModel: value }));
    const pickers = [
      routerPicker,
      modelPicker("Highモデル", settings.openRouterHighModel, openRouterModels, (value) => patch({ openRouterHighModel: value })),
      modelPicker("Middleモデル", settings.openRouterMiddleModel, openRouterModels, (value) => patch({ openRouterMiddleModel: value })),
      modelPicker("Lowモデル", settings.openRouterLowModel, openRouterModels, (value) => patch({ openRouterLowModel: value })),
      modelPicker("画像解析モデル", settings.openRouterVisionModel || "z-ai/glm-5.3-flash", openRouterModels, (value) => patch({ openRouterVisionModel: value })),
    ];
    const modelSelectionHint = el("p", {
      class: "hint",
      label: "モデルを選択するにはOpenRouterの接続確認をクリックしてください。",
      hidden: !settings.openRouterApiKey?.trim() || openRouterModels.length > 0,
    });
    jevKey.querySelector("input").addEventListener("input", (event) => {
      modelSelectionHint.hidden = !event.target.value.trim() || openRouterModels.length > 0;
    });
    const refreshPickers = (models) => {
      openRouterModels = models;
      modelSelectionHint.hidden = models.length > 0 || !jevKey.querySelector("input").value.trim();
      for (const picker of pickers) picker.setModels(picker === routerPicker ? routerModels(models) : models);
    };
    const pickerGroup = el("div", { class: "openrouter-models" }, ...pickers,
      el("p", { class: "hint", label: "Lowはthinking無効、最大1,024トークン、temperature 0.1で呼び出します" }),
      el("p", { class: "hint", label: "画像解析モデルには画像入力に対応したモデルを選んでください。" }));
    const openRouterCheck = connectionCheck(
      () => patch({ openRouterApiKey: jevKey.querySelector("input").value.trim() }),
      { fetchModels: () => api.openRouterModels(), label: "OpenRouterの接続確認", onModels: (models) => {
        refreshPickers(models);
      } },
    );
    return el("div", { class: "settings-block", id: "openrouter-settings" },
      jevKey,
      openRouterCheck,
      modelSelectionHint,
      pickerGroup,
    );
  }

  // Web search is the one tool with a key of the user's own. Everything else a
  // persona can reach - map endpoints, MCP servers - is the operator's
  // configuration, the same for everyone, and not shown here.
  function drawTools() {
    searchControls.replaceChildren();
    const provider = !settings.openRouterMode && settings.chatProvider;
    const profile = settings.providerProfiles?.[provider] || {};
    const native = Boolean(provider && profile.nativeWebSearch);
    if (provider === "openai" || provider === "gemini") {
      const name = provider === "openai" ? "OpenAI Web Search" : "Google Search";
      searchControls.append(select("検索サービス", native ? "native" : "tavily", [["tavily", "Tavily"], ["native", name]], async value => {
        await patch(() => ({ providerProfiles: { ...settings.providerProfiles, [provider]: { ...settings.providerProfiles?.[provider], nativeWebSearch: value === "native" } } }));
        drawTools();
      }));
    }
    const search = settings.search ?? {};
    const apiKey = field("Tavily APIキー", search.apiKey,
      (value) => patch({ search: { apiKey: value } }), {
        type: "password",
        hint: "Web検索に使います。AIモデルのAPIキーとは別です。Web検索を使用しない場合は空欄にしてください",
      });
    const result = el("div");
    const check = el("button", {
      class: "chip",
      label: "Web検索の接続確認",
      onclick: async () => {
        check.disabled = true;
        check.textContent = t("接続中…");
        try {
          if (native) await saving;
          if (!native && !await patch({ search: { apiKey: apiKey.querySelector("input").value.trim() } })) return;
          const answer = await api.checkSearch();
          if (native && provider === "gemini" && answer?.text) result.replaceChildren(googleSearchAnswer(answer));
          toast(t("Web検索に接続できました"));
        } catch (error) {
          toast(String(error.message || error), "error");
        } finally {
          check.disabled = false;
          check.textContent = t("Web検索の接続確認");
        }
      },
    });
    if (native) {
      searchControls.append(el("p", { class: "hint", label: "内蔵検索に対応する標準モデルと、このプロバイダーの API キーを使います。接続確認では1回検索します。" }));
      if (!profile.apiKey?.trim() || !profile.middleModel?.trim()) {
        check.disabled = true;
        searchControls.append(el("p", { class: "hint warn", label: !profile.apiKey?.trim()
          ? "「モデル」でこのプロバイダーの API キーを入力してください。"
          : "「モデル」で「モデル一覧を取得」を押し、内蔵検索に対応する「標準モデル」を選んでください。" }));
      }
      if (provider === "gemini") searchControls.append(el("p", { class: "hint", label: "初回は自動で検索し、出典と検索候補を表示します。次回からは自分の履歴に保存した回答を表示します。" }));
    } else searchControls.append(
      el("p", { class: "hint", label: "Tavilyは毎月1,000クレジットまで無料で使えます。登録にはクレジットカードが必要です。" }),
      el("a", { href: "https://app.tavily.com", target: "_blank", rel: "noopener noreferrer", text: t("APIキーを取得") }),
      apiKey,
    );
    searchControls.append(el("div", { class: "compose-row" }, check), result);
  }

  // Markdown in your own words is opt-in: a persona's reply is rendered
  // because nobody edits those, but what you write is yours, and writing
  // Markdown is a decision, not a default. Editing stays what it has always
  // been - the source, written directly.
  function drawInput(into) {
    const markdown = el("input", { type: "checkbox", checked: !!settings.markdownInput });
    markdown.addEventListener("change", () => void patch({ markdownInput: markdown.checked }));
    into.append(
      el("h3", { label: "入力" }),
      el("label", { class: "field check-field" }, switchControl(markdown), el("span", { label: "入力内容をマークダウンとして扱う" })),
      el("p", {
        class: "hint",
        label: "ONにすると、あなたの投稿と返信もマークダウンとして表示します。編集はマークダウンをそのまま書きます。担当の返事は常にマークダウンで表示します。",
      }),
    );
  }

  // Whether the external agent is used at all. Pausing keeps every persona's
  // planner choice for when it is switched back on. How long an ask waits is
  // each connection's own.
  function drawExternalAgent(into, onPause) {
    const agent = settings.externalAgent || {};
    const save = async (change) => {
      const saved = await patch({ externalAgent: { ...(settings.externalAgent || {}), ...change } });
      if (saved) onMCPChange?.();
      return saved;
    };
    const enabled = el("input", { type: "checkbox", checked: !agent.paused });
    enabled.addEventListener("change", async () => {
      enabled.disabled = true;
      if (await save({ paused: !enabled.checked })) onPause?.();
      else enabled.checked = !enabled.checked;
      enabled.disabled = false;
    });
    into.append(
      el("label", { class: "field check-field" }, switchControl(enabled), el("span", { label: "外部エージェントを使う" })),
      el("p", { class: "hint", label: "OFFにすると、外部エージェントからの接続を受け付けず、外部エージェントを優先する担当も内蔵モデルで考えます。担当ごとの設定はそのまま残ります。" }),
      // Nothing switches direct requests on: naming the agent is the choice.
      el("p", { class: "hint", label: "@外部エージェント・@エージェント・@agent で呼びかけた投稿は、担当を通さず外部エージェントに直接届き、返信でそのままやりとりできます。メール送信のような操作も外部エージェントが自分の道具で行います。依頼中の投稿の🔔で、その依頼の返信をプッシュ通知するか選べます。" }),
    );
  }

  // The level meter opens a microphone of its own, so it runs only while the
  // reader asks for it here and never beside dictation.
  function micCheck() {
    const meterNode = el("span", { class: "mic-meter", ariaHidden: "true" });
    const meter = createAudioMeter(meterNode);
    const button = el("button", { class: "chip", type: "button", label: "マイク確認" });
    let stream = null;
    let request = 0;
    const stop = () => {
      request++;
      stream?.getTracks().forEach((track) => track.stop());
      stream = null;
      meter.detach();
      button.textContent = t("マイク確認");
    };
    button.addEventListener("click", () => {
      if (stream) {
        stop();
        return;
      }
      const current = ++request;
      button.textContent = t("マイクを準備しています…");
      Promise.resolve().then(() => navigator.mediaDevices.getUserMedia({ audio: true })).then((opened) => {
        if (current !== request) {
          opened.getTracks().forEach((track) => track.stop());
          return;
        }
        stream = opened;
        button.textContent = t("確認を終える");
        void meter.attach(opened);
      }).catch(() => {
        if (current !== request) return;
        stop();
        toast(t("マイクを取得できませんでした。"), "error");
      });
    });
    stopMicCheck = stop;
    return el("div", { class: "compose-row" }, button, meterNode);
  }

  function drawSpeech(into) {
    const speech = settings.speech ?? {};
    const languages = speechLanguageOptions(speech.language || "auto");
    into.append(
      el("h3", { label: "音声入力" }),
      el("p", { class: "hint", label: "ブラウザ音声認識" }),
      select("自動送信前にAIで文章を整える", String(!!speech.formatBeforeSend),
        [["false", "OFF"], ["true", "ON"]],
        (next) => patchSpeech({ formatBeforeSend: next === "true" }),
        "終了フレーズで送信するときだけ、lowモデルが意味を変えずに句読点や言いよどみを整えます"),
      select("言語", speech.language || "auto", languages.map((item) => [item.value, item.label]),
        (next) => patchSpeech({ language: next })),
      select("無音で自動停止", String(speech.silenceSeconds ?? 3),
        [["0", "しない"], ...Array.from({ length: 10 }, (_, i) => [String(i + 1), t("{0}秒", i + 1)])],
        (next) => patchSpeech({ silenceSeconds: Number(next) })),
      field("送信の合図", speech.sendPhrase, (value) => patchSpeech({ sendPhrase: value }), {
        hint: "話し終わりの合図。これで投稿されます。空欄で無効",
      }),
      micCheck(),
    );
  }

  function drawReadAloud(into) {
    into.append(el("h3", { label: "読み上げ" }));
    const rate = el("input", {
      type: "range", min: "0.5", max: "2", step: "0.1", value: String(settings.readAloudRate || 1.2),
    });
    const rateValue = el("span", { class: "hint", text: `${Number(settings.readAloudRate || 1.2).toFixed(1)}×` });
    rate.addEventListener("input", () => {
      rateValue.textContent = `${Number(rate.value).toFixed(1)}×`;
      speaker.setRate(Number(rate.value));
    });
    rate.addEventListener("change", () => void patch({ readAloudRate: Number(rate.value) }));
    const voices = speaker.voices();
    const voice = el("select", {},
      el("option", { value: "", label: "既定の声" }),
      voices.map((name) => el("option", { value: name, text: name, selected: name === settings.readAloudVoice })));
    voice.addEventListener("change", () => {
      speaker.setVoice(voice.value);
      void patch({ readAloudVoice: voice.value });
    });
    into.append(
      el("label", { class: "field" }, el("span", { label: "速さ" }), rate, rateValue),
      el("label", { class: "field" }, el("span", { label: "声" }), voice),
    );
  }

  // The backup is the user's own data as the files a development kakeratta
  // reads. Where it comes from depends on the deployment: a hosted workspace
  // writes it to storage and answers with a link over the event stream, a
  // laptop streams it down the response. The page treats both the same - it
  // waits for a link, then follows it.
  function startExport() {
    exporting = true;
    exportLink = null;
    drawExportRow();
    api.startExport().then((started) => {
      if (started?.state === "ready" && started.url) finishExport(started);
      else watchExport();
    }).catch((error) => {
      exporting = false;
      drawExportRow();
      toast(String(error.message || error), "error");
    });
  }

  // A big workspace takes minutes to write out, so the answer comes later and
  // over the same channel a reaction would.
  function watchExport() {
    stopExportWatch();
    stopExportWatch = api.on((name, data) => {
      if (name !== "export") return;
      if (data?.state === "ready" && data.url) return finishExport(data);
      if (data?.state !== "failed") return;
      stopWatching();
      exporting = false;
      drawExportRow();
      toast(t("書き出しできませんでした"), "error");
    });
  }

  function stopWatching() {
    stopExportWatch();
    stopExportWatch = () => {};
  }

  function finishExport(ready) {
    stopWatching();
    exporting = false;
    exportLink = { url: ready.url, name: ready.name || "" };
    drawExportRow();
    // The download starts on its own and stays on the page; the link remains
    // for a browser that would rather be clicked.
    try {
      globalThis.location.assign(exportLink.url);
    } catch {
      /* the link is there to follow */
    }
  }

  function drawExportRow() {
    if (!exportRow) return;
    clear(exportRow);
    const start = el("button", {
      class: "chip",
      label: exporting ? "書き出し中…" : "zipに書き出す",
      onclick: () => startExport(),
    });
    if (exporting) start.setAttribute("disabled", "");
    exportRow.append(start);
    if (exportLink) {
      exportRow.append(el("a", {
        class: "chip", href: exportLink.url, download: exportLink.name, label: "ダウンロード",
      }));
    }
  }

  function drawBackup(into) {
    exportRow = el("div", { class: "compose-row" });
    into.append(
      el("h3", { label: "バックアップ" }),
      el("p", {
        class: "hint",
        label: "投稿・担当・メモ・画像を、開発環境でそのまま動く構成のままzipに書き出します。APIキーやBlueskyなどの接続は入らないので、復元先では入れ直してください。",
      }),
      exportRow,
    );
    drawExportRow();
  }

  // Leaving is the one thing here that takes away rather than adds, and the
  // whole of it at once: everything the account holds, and the account. A
  // button that erases years of notes should not be a slip of the thumb from
  // the backup button above it, so the word is asked for, and the backup is
  // pointed at first.
  let closingRow = null;
  let closing = false;
  function drawClosingRow() {
    if (!closingRow) return;
    clear(closingRow);
    const button = el("button", {
      class: "chip danger",
      label: closing ? "削除しています…" : "すべて削除して利用を停止する",
      onclick: () => void closeAccountNow(),
    });
    if (closing) button.setAttribute("disabled", "");
    closingRow.append(button);
  }

  async function closeAccountNow() {
    if (closing) return;
    const word = t("削除");
    const typed = globalThis.prompt?.(t("投稿・担当・メモ・画像・設定・接続をすべて削除して、利用を停止します。元に戻せません。続けるには「{0}」と入力してください。", word));
    if ((typed ?? "").trim().toLowerCase() !== word.toLowerCase()) return;
    closing = true;
    drawClosingRow();
    try {
      await api.closeAccount();
      await closeAccount();
    } catch (error) {
      closing = false;
      drawClosingRow();
      toast(String(error?.message || t("削除できませんでした。もう一度お試しください")), "error");
    }
  }

  function drawClosing(into) {
    closingRow = el("div", { class: "compose-row" });
    into.append(
      el("h3", { class: "danger", label: "利用停止" }),
      el("p", { class: "hint", label: "このアカウントのデータをすべて消して、利用を停止します。必要なものは先に上のバックアップで書き出してください。" }),
      closingRow,
    );
    drawClosingRow();
  }

  function drawProfile() {
    const name = field("表示名", settings.profile?.name || "", async value => {
      await patch({ profile: { ...(settings.profile || {}), name: value } });
    });
    const input = name.querySelector("input");
    input.maxLength = 40;
    input.placeholder = t("あなた");
    const avatar = createAvatarField({ ...userProfile(settings),
      onChange: next => patch({ profile: { ...(settings.profile || {}), ...next } }),
    });
    view.append(el("h3", { label: "プロフィール" }), name, avatar.element);
  }

  // When the account's day runs: the day's summary, then the check-ins of the
  // personas with memory. Left to the app, it picks a minute between 07:00
  // and 21:00 that moves a little from day to day; set, it is that time.
  function drawDaily() {
    const set = !!settings.dailyTime;
    const choose = (label, active, onClick) =>
      el("button", { type: "button", class: `chip${active ? " active" : ""}`, label, "aria-pressed": String(active), onclick: onClick });
    const time = el("input", { type: "time", class: "daily-time-input", value: settings.dailyTime || "08:00", "aria-label": t("毎日の振り返りの時刻") });
    time.addEventListener("change", async () => {
      if (!time.value) return;
      if (!await patch({ dailyTime: time.value })) time.value = settings.dailyTime || "08:00";
    });
    view.append(
      el("h3", { label: "毎日の振り返り" }),
      el("div", { class: "settings-block daily-time" },
        el("div", { class: "daily-time-modes", role: "group", "aria-label": t("毎日の振り返りの時刻") },
          choose("おまかせ", !set, () => { if (set) void patch({ dailyTime: "" }).then(draw); }),
          choose("時刻を指定", set, () => { if (!set) void patch({ dailyTime: time.value || "08:00" }).then(draw); })),
        set ? time : el("p", { class: "daily-time-auto", label: "7時〜21時のどこかで本体が決めます（日によって少しずつ動きます）。" }),
        el("p", { class: "hint", label: "記憶のある担当が、その日の出来事のまとめを読んで、何かあれば声をかけます。利用者の多い時間帯は混み合うため、遅れることがあります。" })),
    );
  }

  // Preferences kept on this device rather than with the account.
  function drawDevice() {
    view.append(
      el("h3", { label: "この端末" }),
      select("表示言語", getLanguage(), [["en", "English"], ["ja", "日本語"]], (next) => {
        setLanguage(next, { persist: true });
        location.reload();
      }),
      select("文字サイズ", getTextSize(), TEXT_SIZES.map(([id, label]) => [id, label]), setTextSize),
    );
    view.append(installSettingsNode(installPrompt));
    const push = createPushSettings();
    view.append(push.element);
    void push.load();
  }

  // Voice has many controls and the integrations ask their connections about
  // themselves, so each waits in a group of its own.
  function drawGroups() {
    category("音声", (into) => {
      drawSpeech(into);
      drawReadAloud(into);
    });
    category("外部連携", (into) => {
      // The switch only matters once an agent is connected; until then it
      // stays out of sight, like the planner choice on the persona cards.
      const controls = el("div", { class: "settings-block external-agent", hidden: true });
      // The connection says whether it is let in, so it is asked again.
      drawExternalAgent(controls, () => void mcp.load());
      const mcp = createMCPConnection({ controls, onChange: onMCPChange, onState: (connection) => {
        controls.hidden = !connection?.configured;
      } });
      into.append(mcp.element);
      void mcp.load();
      bluesky?.dispose();
      bluesky = createBlueskyConnection();
      into.append(el("h3", { label: "Bluesky連携" }), bluesky.element, createAlexaConnection());
    });
  }

  // Who you are, then the keys that decide whether anything works at all and
  // what they cost; then this device, how you write, when personas look back
  // and your data. The groups follow, and closing the account comes last.
  function draw() {
    if (!settings) return;
    stopMicCheck();
    bluesky?.dispose();
    bluesky = null;
    clear(view);
    drawProfile();
    drawAI();
    searchControls = el("div", { class: "settings-block" });
    view.append(el("h3", { label: "Web検索" }), searchControls);
    drawTools();
    view.append(createUsage().element);
    drawDevice();
    drawInput(view);
    drawDaily();
    drawBackup(view);
    drawGroups();
    if (closeAccount) drawClosing(view);
  }

  return { element: view, load, draw, settings: () => settings, stopMicCheck: () => stopMicCheck() };
}
