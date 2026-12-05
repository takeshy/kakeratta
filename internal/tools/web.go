package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/takeshy/kakeratta/internal/timeline"
	"github.com/takeshy/kakeratta/internal/websearch"
)

var webSearch = Tool{
	Name: "web_search",
	Parameters: map[string]any{"type": "object", "properties": map[string]any{
		"query":      map[string]any{"type": "string", "description": "検索する語句"},
		"topic":      map[string]any{"type": "string", "enum": []string{"general", "news"}, "description": "通常はgeneral。最新のニュース・報道を調べるときはnews"},
		"time_range": map[string]any{"type": "string", "enum": []string{"day", "week", "month", "year"}, "description": "現在から遡る検索期間。newsで期間省略時はday"},
		"start_date": map[string]any{"type": "string", "description": "この日より後に公開された情報。YYYY-MM-DD。time_rangeと併用不可"},
		"end_date":   map[string]any{"type": "string", "description": "この日より前に公開された情報。YYYY-MM-DD。time_rangeと併用不可"},
	}, "required": []any{"query"}},
	Usage: `web_search — Webを検索する。ユーザーから実際にWeb検索や出典の確認を依頼されたら、既知の話題でも回答前にreadでこの道具を呼ぶ。queryには調べる対象と回答に必要な条件を含める。最新ニュースや毎朝のニュース配信ではtopic:newsとtime_range:dayを使い、ユーザー指定の期間があれば優先する。結果不足で期間を広げる場合はその期間と公開日時を回答で区別する。検索順位を新しさ順とみなさず、日付不明の記事を今日のニュースと断定しない。`,
	run: func(ctx context.Context, r *Registry, args Args, _ *timeline.Place) (Result, error) {
		query := args.str("query")
		if query == "" {
			return Result{}, errNoQuery
		}
		options := websearch.SearchOptions{}
		for name, target := range map[string]*string{"topic": &options.Topic, "time_range": &options.TimeRange, "start_date": &options.StartDate, "end_date": &options.EndDate} {
			if value, exists := args[name]; exists {
				text, ok := value.(string)
				if !ok || strings.TrimSpace(text) == "" {
					return Result{}, fmt.Errorf("%s は空でない文字列で指定してください", name)
				}
				*target = strings.TrimSpace(text)
			}
		}
		if native := r.nativeSearch; native != nil {
			if err := options.Validate(); err != nil {
				return Result{}, err
			}
			if !native.Enabled() {
				return Result{}, websearch.ErrNotConfigured
			}
			if native.Provider == "gemini" {
				return Result{Text: "この検索の回答と出典は、投稿者の画面で Google 検索を使って直接表示します。検索結果を推測せず、追加の検索が不要なら回答を完了してください。", Sources: []timeline.Source{{GoogleSearchQuery: options.NativeQuery(query)}}}, nil
			}
			answer, err := native.OpenAISearch(ctx, options.NativeQuery(query))
			if observe := r.config.ObserveWebSearch; observe != nil {
				observe(ctx, err != nil)
			}
			if err != nil {
				return Result{}, err
			}
			return Result{Text: answer.Text, Sources: answer.Sources}, nil
		}
		client := websearch.New(r.tavilyKey)
		client.Observe = r.config.ObserveWebSearch
		results, err := client.SearchWithOptions(ctx, query, int(args.num("limit", 5)), options)
		if err != nil {
			return Result{}, err
		}
		if len(results) == 0 {
			return Result{Text: "検索結果はありませんでした。"}, nil
		}
		out := Result{Text: websearch.Lines(results)}
		for _, hit := range results {
			out.Sources = append(out.Sources, timeline.Source{Label: hit.Title, URL: hit.URL})
		}
		return out, nil
	},
}
