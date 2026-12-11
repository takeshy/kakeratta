package store

import (
	"path/filepath"
	"strings"
	"time"
)

// Provider is where the models run.
//
// The SPA never talks to any of them: it talks to this app, and this app talks
// to the provider. The keys are here because they cannot be in a browser.
type Provider string

const (
	ProviderNebius Provider = "nebius"
	ProviderOpenAI Provider = "openai-compatible"
)

// Nebius Token Factory is the default. Its inference API is OpenAI-compatible,
// so nothing else in the app changes when it is swapped out.
const (
	NebiusBaseURL     = "https://api.tokenfactory.nebius.com/v1"
	OpenRouterBaseURL = "https://openrouter.ai/api/v1"

	NemotronLightning   = "nvidia/Nemotron-3_5-Lightning"
	NemotronNano        = "nvidia/NVIDIA-Nemotron-3-Nano-30B-A3B"
	LegacyNemotronSuper = "nvidia/nemotron-3-super-120b-a12b"
	NemotronSuperVL     = "nvidia/Nemotron-3.5-Super-VL"
	// LegacyNemotronUltra was retired from Token Factory serverless on
	// 2026-12-21; Nebius names Super VL as its replacement. It stays only so
	// earlier usage records keep their price.
	LegacyNemotronUltra = "nvidia/Nemotron-3-Ultra-550b-a55b"
	NebiusVision        = "zai-org/GLM-5.3-Flash"
	OpenRouterRouter    = "~typesafe/jev-latest"
	OpenRouterHigh      = "moonshotai/kimi-k3.1-pro"
	OpenRouterMiddle    = "deepseek/deepseek-v4.1-flash-1017"
	OpenRouterLow       = OpenRouterMiddle
	OpenRouterVision    = "z-ai/glm-5.3-flash"
)

// Profile holds display preferences independently of authentication.
type Profile struct {
	Name   string `json:"name,omitempty"`
	Icon   string `json:"icon,omitempty"`
	Avatar string `json:"avatar,omitempty"`
}

// InferenceProfile is a direct provider's own key and task-specific model choices.
// Empty overrides use MiddleModel, except for providers with a native Decisions router.
// The original provider remains available for embeddings.
type InferenceProfile struct {
	MiddleEffort    string `json:"middleEffort,omitempty"`
	LowEffort       string `json:"lowEffort,omitempty"`
	NativeWebSearch bool   `json:"nativeWebSearch,omitempty"`
	APIKey          string `json:"apiKey"`
	MiddleModel     string `json:"middleModel"`
	RouterModel     string `json:"routerModel"`
	HighModel       string `json:"highModel"`
	LowModel        string `json:"lowModel"`
	VisionModel     string `json:"visionModel"`
}

// SlotEffort resolves a saved effort for a direct provider. "default" leaves it to the model.
func SlotEffort(saved, initial string) string {
	switch saved {
	case "default":
		return ""
	case "low", "medium", "high":
		return saved
	default:
		return initial
	}
}

const (
	OpenAIBaseURL = "https://api.openai.com/v1"
	GeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
)

// DecisionModel selects the provider's native classifier for subject routing.
func DecisionModel(provider string) string {
	switch provider {
	case "openai":
		return "gpt-6-luna"
	case "gemini":
		return "gemini-decision-1"
	default:
		return ""
	}
}

// DirectEndpoint only resolves named, fixed inference endpoints.
func DirectEndpoint(provider string) string {
	switch provider {
	case "openai":
		return OpenAIBaseURL
	case "gemini":
		return GeminiBaseURL
	}
	return ""
}

// Settings are profile preferences, model configuration and the user's search key.
// Map endpoints and MCP servers belong to the operator's tools.Config.
type Settings struct {
	Profile          Profile                     `json:"profile"`
	ChatProvider     string                      `json:"chatProvider,omitempty"`
	ProviderProfiles map[string]InferenceProfile `json:"providerProfiles,omitempty"`
	Provider         Provider                    `json:"provider"`
	BaseURL          string                      `json:"baseUrl"`
	APIKey           string                      `json:"apiKey"`

	// Middle handles ordinary answers, high handles explicit deep requests,
	// and low handles optional dictation polishing.
	//
	// An empty high tier uses Nemotron Ultra on Token Factory. Other endpoints
	// retain the fallback to the tier below.
	LowModel    string `json:"lowModel"`
	MiddleModel string `json:"middleModel"`
	HighModel   string `json:"highModel"`
	// VisionModel reads a capture once for everyone. On Nebius, an empty
	// selection uses the vision default, never a text-only conversation model.
	VisionModel string `json:"visionModel"`
	RouterModel string `json:"routerModel"`

	// JevEnabled is retained only to migrate legacy settings to a Router selection.
	JevEnabled            bool   `json:"jevEnabled"`
	OpenRouterAPIKey      string `json:"openRouterApiKey"`
	OpenRouterMode        bool   `json:"openRouterMode"`
	OpenRouterRouterModel string `json:"openRouterRouterModel"`
	OpenRouterHighModel   string `json:"openRouterHighModel"`
	OpenRouterMiddleModel string `json:"openRouterMiddleModel"`
	OpenRouterLowModel    string `json:"openRouterLowModel"`
	OpenRouterVisionModel string `json:"openRouterVisionModel"`

	// Active is which personas are in the room, in order.
	//
	// There is no ceiling. The central routing is what makes that safe: a post
	// wakes the few personas it was routed to, not everyone on the list, so
	// adding a domain costs one more line in the routing call rather than one
	// more model call per post.
	Active        []string                `json:"active"`
	DailyCheckIns map[string]DailyCheckIn `json:"dailyCheckIns,omitempty"`
	// Planners names the personas whose planning - reading the context,
	// deciding what to do, writing the workflow - is handed to an external
	// agent over MCP. A persona not named plans in-process.
	Planners map[string]string `json:"planners,omitempty"`
	// ExternalAgent is how long an external planner is waited for before the
	// in-process planner takes the turn back.
	ExternalAgent ExternalAgentSettings `json:"externalAgent"`

	Search SearchSettings `json:"search"`
	Speech SpeechSettings `json:"speech"`

	// TimeZone is the user's own, saved by the page. Everything the app writes
	// for a persona to read - the current time, a note's source label, the wake
	// it was given - is formatted in it, because the server's clock is UTC and
	// means nothing to the person reading the timeline.
	TimeZone string `json:"timeZone"`

	// HomeScreenLaunched records that the page once ran from a Home Screen
	// icon. iPhone keeps the icon's storage apart from the browser's, so the
	// browser learns of the installation only through the account.
	HomeScreenLaunched bool `json:"homeScreenLaunched,omitempty"`

	// DailyTime is when the account's day runs - the day's summary and the
	// check-ins of the personas with memory - as "HH:MM" in TimeZone. Empty
	// leaves it to the app (see DailyAt).
	DailyTime string `json:"dailyTime,omitempty"`

	// MarkdownInput renders the user's own posts and replies as Markdown. A
	// persona's reply is always rendered; only the user's own words depend on
	// this switch, because only they are edited by hand.
	MarkdownInput bool `json:"markdownInput"`

	ReadAloudRate  float64 `json:"readAloudRate"`
	ReadAloudVoice string  `json:"readAloudVoice"`
}

// SpeechSettings configures browser dictation and optional automatic-send polishing.
// Speech recognition runs only in the browser; there is no transcription API.
type SpeechSettings struct {
	FormatBeforeSend bool   `json:"formatBeforeSend"`
	Provider         string `json:"provider"`
	Language         string `json:"language"`
	SilenceSeconds   int    `json:"silenceSeconds"`
	SendPhrase       string `json:"sendPhrase"`
	Replacements     string `json:"replacements"`
	SymbolCommands   string `json:"symbolCommands"`
}

// PlannerExternal is the Planners value for a persona planned by an external
// agent. Anything else, or no entry, is the in-process planner.
const PlannerExternal = "external"

// ExternalAgentSettings are the waits, in minutes, before an ask falls through
// to the in-process planner: for an agent to claim it, and then for the
// claimed ask to come back as an approved workflow.
//
// Paused sets the external agent aside for a while: every persona plans
// in-process, and each persona's planner choice is kept for when it resumes.
//
// ClaimMinutes is also how long the agent may go without calling in over MCP
// before it is taken to be away: an agent silent that long would not claim an
// ask in time either, so until it calls again every persona plans in-process
// at once instead of waiting out a claim nobody will make.
type ExternalAgentSettings struct {
	ClaimMinutes int  `json:"claimMinutes"`
	PlanMinutes  int  `json:"planMinutes"`
	Paused       bool `json:"paused,omitempty"`
}

const (
	DefaultClaimMinutes = 3
	DefaultPlanMinutes  = 15
	maxWaitMinutes      = 120
)

// ClaimWait is how long an ask waits to be claimed.
func (e ExternalAgentSettings) ClaimWait() time.Duration {
	return time.Duration(e.ClaimMinutes) * time.Minute
}

// PlanWait is how long a claimed ask waits for an approved workflow.
func (e ExternalAgentSettings) PlanWait() time.Duration {
	return time.Duration(e.PlanMinutes) * time.Minute
}

// WaitMinutesOr is a wait in minutes kept within what an ask may wait, or
// the fallback when none is set.
func WaitMinutesOr(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	if value > maxWaitMinutes {
		return maxWaitMinutes
	}
	return value
}

// PlansExternally reports whether a persona's planner is the external agent
// and the external agent is not paused.
func (s Settings) PlansExternally(personaID string) bool {
	return !s.ExternalAgent.Paused && s.Planners[personaID] == PlannerExternal
}

// SearchSettings is the user's Tavily key. The app makes the call; a skill
// never holds a key. The provider field only survives so a key that was issued
// for Brave, which is no longer supported, can be recognised and dropped.
type SearchSettings struct {
	APIKey   string `json:"apiKey"`
	Provider string `json:"provider,omitempty"`
}

func defaultSettings() Settings {
	return Settings{
		Provider:              ProviderNebius,
		BaseURL:               NebiusBaseURL,
		LowModel:              NemotronLightning,
		MiddleModel:           NemotronSuperVL,
		HighModel:             NemotronSuperVL,
		VisionModel:           NebiusVision,
		RouterModel:           NemotronSuperVL,
		OpenRouterRouterModel: OpenRouterRouter,
		OpenRouterHighModel:   OpenRouterHigh,
		OpenRouterMiddleModel: OpenRouterMiddle,
		OpenRouterLowModel:    OpenRouterLow,
		OpenRouterVisionModel: OpenRouterVision,
		Active:                []string{"routine", "infographic"},
		Speech: SpeechSettings{
			Provider:       "browser",
			Language:       "auto",
			SilenceSeconds: 3,
			SendPhrase:     "以上",
		},
		ReadAloudRate: 1.2,
	}
}

// Location is the zone the app formats times in for this workspace. An unset or
// unusable zone falls back to UTC rather than the server's own local time,
// which is whatever the container happens to be set to.
func (s Settings) Location() *time.Location {
	zone := strings.TrimSpace(s.TimeZone)
	if zone == "" || zone == "Local" {
		return time.UTC
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// EndpointFor is the address a provider listens on by default.
func EndpointFor(provider Provider) string {
	switch provider {
	case ProviderOpenAI:
		return OpenAIBaseURL
	default:
		return NebiusBaseURL
	}
}

// ConfiguredSettings preserves empty model fields so editing another setting
// does not turn a model fallback into a permanent model selection.
func (s *Store) ConfiguredSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	settings := defaultSettings()
	_ = readJSON(filepath.Join(s.root, "settings.json"), &settings)
	return normaliseConfiguredSettings(settings)
}

func normaliseConfiguredSettings(settings Settings) Settings {
	if settings.JevEnabled {
		settings.OpenRouterMode = true
		settings.OpenRouterRouterModel = OpenRouterRouter
		settings.JevEnabled = false
	}
	if strings.TrimSpace(settings.RouterModel) == "" {
		settings.RouterModel = NemotronSuperVL
	}
	// Older workspaces saved the entire shipped preset, even when only an unrelated setting changed.
	if settings.OpenRouterMiddleModel == LegacyNemotronSuper &&
		settings.OpenRouterHighModel == "nvidia/nemotron-3-ultra-550b-a55b" &&
		settings.OpenRouterLowModel == "nvidia/nemotron-3.5-lightning" {
		settings.OpenRouterHighModel, settings.OpenRouterLowModel = OpenRouterHigh, OpenRouterLow
	}
	settings.OpenRouterRouterModel = openRouterModel(settings.OpenRouterRouterModel, OpenRouterRouter)
	settings.OpenRouterHighModel = openRouterModel(settings.OpenRouterHighModel, OpenRouterHigh)
	settings.OpenRouterMiddleModel = openRouterModel(settings.OpenRouterMiddleModel, OpenRouterMiddle)
	settings.OpenRouterLowModel = openRouterModel(settings.OpenRouterLowModel, OpenRouterLow)
	settings.OpenRouterVisionModel = openRouterModel(settings.OpenRouterVisionModel, OpenRouterVision)
	settings.Speech.Provider = "browser"
	settings.ExternalAgent.ClaimMinutes = WaitMinutesOr(settings.ExternalAgent.ClaimMinutes, DefaultClaimMinutes)
	settings.ExternalAgent.PlanMinutes = WaitMinutesOr(settings.ExternalAgent.PlanMinutes, DefaultPlanMinutes)
	// Hermes was once a persona of its own; its planning now lives behind
	// each persona, and the old entry would only name a persona that is gone.
	for i := 0; i < len(settings.Active); i++ {
		if settings.Active[i] == "hermes" {
			settings.Active = append(settings.Active[:i:i], settings.Active[i+1:]...)
			i--
		}
	}
	if settings.Search.Provider == "brave" {
		settings.Search.APIKey = ""
	}
	settings.Search.Provider = ""
	if settings.ReadAloudRate <= 0 {
		settings.ReadAloudRate = 1.2
	}
	if settings.Provider == "" {
		settings.Provider = ProviderNebius
	}
	if strings.TrimSpace(settings.BaseURL) == "" {
		settings.BaseURL = EndpointFor(settings.Provider)
	}
	// Nebius' own endpoint runs the models the app ships with: nobody picks
	// them, and whatever an older version saved there is not a choice.
	// Custom endpoints and providers keep their models.
	if usesNebiusEndpoint(settings) {
		settings = nebiusModels(settings)
	}
	return settings
}

// Existing workspaces can have the retired Super ID in any OpenRouter slot.
func openRouterModel(saved, fallback string) string {
	id := strings.TrimSpace(saved)
	if id == "" {
		return fallback
	}
	base, _, _ := strings.Cut(id, ":")
	if strings.EqualFold(base, LegacyNemotronSuper) {
		if base == id {
			return fallback
		}
		// Keep explicit variants such as :free on the successor Nemotron model.
		return "nvidia/nemotron-3.5-super-vl" + id[len(base):]
	}
	return saved
}

func nebiusModels(settings Settings) Settings {
	settings.LowModel, settings.MiddleModel, settings.HighModel = NemotronLightning, NemotronSuperVL, NemotronSuperVL
	settings.VisionModel, settings.RouterModel = NebiusVision, NemotronSuperVL
	return settings
}

// stored leaves Nebius' models out of what is saved, so a later version's
// defaults are not held back by an earlier one's.
func stored(settings Settings) Settings {
	if usesNebiusEndpoint(settings) {
		settings.LowModel, settings.MiddleModel, settings.HighModel, settings.VisionModel, settings.RouterModel = "", "", "", "", ""
	}
	return settings
}

// Endpoint is where the model key in these settings is sent: the saved address,
// or the provider's default when none is saved.
func (settings Settings) Endpoint() string {
	provider := settings.Provider
	if provider == "" {
		provider = ProviderNebius
	}
	endpoint := strings.TrimSpace(settings.BaseURL)
	if endpoint == "" {
		endpoint = EndpointFor(provider)
	}
	return strings.TrimRight(endpoint, "/")
}

func usesNebiusEndpoint(settings Settings) bool {
	return settings.Provider == ProviderNebius && strings.TrimRight(strings.TrimSpace(settings.BaseURL), "/") == NebiusBaseURL
}

func (s *Store) Settings() Settings {
	return effectiveSettings(s.ConfiguredSettings())
}

func effectiveSettings(settings Settings) Settings {
	if strings.TrimSpace(settings.MiddleModel) == "" {
		settings.MiddleModel = settings.LowModel
	}
	if strings.TrimSpace(settings.HighModel) == "" {
		settings.HighModel = settings.MiddleModel
		if usesNebiusEndpoint(settings) {
			settings.HighModel = NemotronSuperVL
		}
	}
	if strings.TrimSpace(settings.VisionModel) == "" {
		settings.VisionModel = settings.LowModel
		if usesNebiusEndpoint(settings) {
			settings.VisionModel = NebiusVision
		}
	}
	return settings
}

func (s *Store) SaveSettings(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(filepath.Join(s.root, "settings.json"), stored(settings))
}
