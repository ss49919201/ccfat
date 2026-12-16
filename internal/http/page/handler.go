package page

import (
	"bytes"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"github.com/ss49919201/ccfat/internal/http/session"
	"github.com/ss49919201/ccfat/internal/store"
)

// API からリダイレクトされる際の ?error= の値と表示メッセージの対応
var errorMessages = map[string]string{
	"invalid_credentials": "ユーザー名またはパスワードが違います",
	"invalid_brew":        "入力内容に誤りがあります",
	"too_many_requests":   "エラーが発生しました。時間をおいて再度お試しください",
	"internal":            "エラーが発生しました。時間をおいて再度お試しください",
}

type layoutData struct {
	Title    string
	SignedIn bool
	Error    string
}

func newLayoutData(r *http.Request, title string, signedIn bool) layoutData {
	return layoutData{
		Title:    title,
		SignedIn: signedIn,
		Error:    errorMessages[r.URL.Query().Get("error")],
	}
}

// 抽出記録一覧ページを返すハンドラ
// 抽出記録を追加できる
// ログイン必要
// ログインしてなかったらSignInページへリダイレクト
func BrewListHandler(st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := session.UserID(r, st)
		if !ok {
			http.Redirect(w, r, "/signin", http.StatusSeeOther)
			return
		}

		brews, err := st.ListBrews(r.Context(), userID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		beans, err := st.ListBeans(r.Context(), userID)
		if err != nil {
			internalError(w, r, err)
			return
		}

		// 登録済みの豆を選んだときに焙煎度を自動で選択するため
		beanRoasts := make(map[string]store.Roast, len(beans))
		for _, b := range beans {
			beanRoasts[b.Name] = b.Roast
		}

		render(w, r, brewListTmpl, struct {
			layoutData
			Brews      []store.Brew
			Beans      []store.Bean
			BeanRoasts map[string]store.Roast
			Roasts     []store.Roast
			Now        string
		}{
			layoutData: newLayoutData(r, "抽出記録", true),
			Brews:      brews,
			Beans:      beans,
			BeanRoasts: beanRoasts,
			Roasts:     store.Roasts,
			Now:        time.Now().Format("2006-01-02T15:04"),
		})
	})
}

// SignInページを返すハンドラ
func SignInHandler(st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := session.UserID(r, st); ok {
			http.Redirect(w, r, "/brews", http.StatusSeeOther)
			return
		}
		render(w, r, signInTmpl, newLayoutData(r, "Sign In", false))
	})
}

func render(w http.ResponseWriter, r *http.Request, t *template.Template, data any) {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	buf.WriteTo(w)
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "page handler failed", "path", r.URL.Path, "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

var layoutTmpl = template.Must(template.New("layout").Parse(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} | ccfat</title>
<style>
:root {
	--bg: #faf7f2;
	--surface: #ffffff;
	--text: #2b2118;
	--muted: #7a6a5c;
	--border: #e4dbd0;
	--accent: #7b4a2a;
	--accent-text: #ffffff;
	--error-bg: #fdecea;
	--error-text: #8a1f11;
}
@media (prefers-color-scheme: dark) {
	:root {
		--bg: #1c1713;
		--surface: #26201b;
		--text: #eee5db;
		--muted: #a8998b;
		--border: #3a312a;
		--accent: #c58b5c;
		--accent-text: #1c1713;
		--error-bg: #3d1f1a;
		--error-text: #f4b8ad;
	}
}
* { box-sizing: border-box; }
body {
	margin: 0;
	background: var(--bg);
	color: var(--text);
	font-family: system-ui, -apple-system, "Hiragino Sans", "Noto Sans JP", sans-serif;
	line-height: 1.6;
}
header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	padding: 12px 16px;
	border-bottom: 1px solid var(--border);
	background: var(--surface);
}
header a.brand { color: var(--text); font-weight: 700; text-decoration: none; }
main { max-width: 960px; margin: 0 auto; padding: 24px 16px; }
h1 { font-size: 1.5rem; margin: 0 0 16px; }
h2 { font-size: 1.15rem; margin: 32px 0 12px; }
a { color: var(--accent); }
.card {
	background: var(--surface);
	border: 1px solid var(--border);
	border-radius: 8px;
	padding: 16px;
}
.narrow { max-width: 400px; margin: 0 auto; }
.error {
	background: var(--error-bg);
	color: var(--error-text);
	border-radius: 6px;
	padding: 8px 12px;
	margin-bottom: 16px;
}
form.grid {
	display: grid;
	/* 狭い画面では1列にし、datetime-local の表示切れを防ぐ */
	grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
	gap: 12px;
}
form.stack { display: grid; gap: 12px; }
label { display: grid; gap: 4px; min-width: 0; font-size: 0.875rem; color: var(--muted); }
.full { grid-column: 1 / -1; }
input, select, textarea {
	font: inherit;
	color: var(--text);
	background: var(--bg);
	border: 1px solid var(--border);
	border-radius: 6px;
	padding: 8px 10px;
	width: 100%;
	max-width: 100%;
	min-width: 0;
}
/* iOS WebKit は date/time 系を MenulistButton として描画し、width:100% を
   無視して content-box + 大きな min-width を強制する。appearance:none で止める。 */
input[type="date"],
input[type="time"],
input[type="datetime-local"],
input[type="month"],
input[type="week"] {
	-webkit-appearance: none;
	appearance: none;
	display: block;
	box-sizing: border-box;
	width: 100%;
	max-width: 100%;
	min-width: 0;
	text-align: left;
}
input[type="date"]::-webkit-date-and-time-value,
input[type="time"]::-webkit-date-and-time-value,
input[type="datetime-local"]::-webkit-date-and-time-value,
input[type="month"]::-webkit-date-and-time-value,
input[type="week"]::-webkit-date-and-time-value {
	margin: 0;
	text-align: left;
	min-height: 1.2em;
	min-height: 1lh;
}
input::-webkit-datetime-edit { padding: 0; }
input::-webkit-datetime-edit-fields-wrapper { padding: 0; }
input::-webkit-calendar-picker-indicator { padding-block: 0; margin-block: 0; cursor: pointer; }
textarea { min-height: 64px; resize: vertical; }
button {
	font: inherit;
	font-weight: 600;
	border: 0;
	border-radius: 6px;
	padding: 8px 16px;
	background: var(--accent);
	color: var(--accent-text);
	cursor: pointer;
}
button.link { background: none; color: var(--accent); padding: 0; font-weight: 400; }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; font-size: 0.9rem; }
th, td { text-align: left; padding: 8px; border-bottom: 1px solid var(--border); white-space: nowrap; }
th { color: var(--muted); font-weight: 600; }
td.note { white-space: pre-wrap; min-width: 200px; }
td.num { text-align: right; font-variant-numeric: tabular-nums; }
.empty { color: var(--muted); }
</style>
</head>
<body>
<header>
	<a class="brand" href="/brews">ccfat</a>
	{{if .SignedIn}}
	<form method="post" action="/api/signout"><button class="link" type="submit">Sign Out</button></form>
	{{end}}
</header>
<main>
{{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}
{{template "content" .}}
</main>
</body>
</html>
`))

func newPageTmpl(content string) *template.Template {
	return template.Must(template.Must(layoutTmpl.Clone()).Parse(content))
}

var brewListTmpl = newPageTmpl(`{{define "content"}}
<h1>抽出記録</h1>

<section class="card">
	<form class="grid" method="post" action="/api/brews">
		<label class="full">日時<input type="datetime-local" name="brewed_at" value="{{.Now}}" required></label>
		<label>豆<input id="bean-name" name="bean_name" list="beans" required maxlength="100"></label>
		<datalist id="beans">{{range .Beans}}<option value="{{.Name}}">{{end}}</datalist>
		<label>焙煎度
			<select id="bean-roast" name="bean_roast">
				<option value="">未設定</option>
				{{range .Roasts}}<option value="{{.}}">{{.Label}}</option>{{end}}
			</select>
		</label>
		<label>粉量 (g)<input type="number" name="dose_g" step="0.1" min="0.1" required></label>
		<label>湯量 (g)<input type="number" name="water_g" step="1" min="1" required></label>
		<label>湯温 (℃)<input type="number" name="water_temp_c" step="0.5" min="0" max="100"></label>
		<label>抽出時間 (秒)<input type="number" name="brew_time_sec" step="1" min="0"></label>
		<label>挽き目<input name="grind" maxlength="100"></label>
		<label class="full">メモ<textarea name="note" maxlength="1000"></textarea></label>
		<div class="full"><button type="submit">追加</button></div>
	</form>
</section>
<script>
const beanRoasts = {{.BeanRoasts}};
document.getElementById("bean-name").addEventListener("input", (e) => {
	const roast = beanRoasts[e.target.value];
	if (roast) document.getElementById("bean-roast").value = roast;
});
</script>

<h2>履歴</h2>
{{if .Brews}}
<div class="table-wrap">
<table>
	<thead>
		<tr><th>日時</th><th>豆</th><th>焙煎度</th><th>粉量</th><th>湯量</th><th>比率</th><th>湯温</th><th>時間</th><th>挽き目</th><th>メモ</th></tr>
	</thead>
	<tbody>
	{{range .Brews}}
		<tr>
			<td>{{.BrewedAt.Format "2006-01-02 15:04"}}</td>
			<td>{{.BeanName}}</td>
			<td>{{or .BeanRoast.Label "-"}}</td>
			<td class="num">{{printf "%.1f" .DoseG}}g</td>
			<td class="num">{{printf "%.0f" .WaterG}}g</td>
			<td class="num">{{.Ratio}}</td>
			<td class="num">{{with .WaterTempC}}{{.}}℃{{else}}-{{end}}</td>
			<td class="num">{{with .BrewTimeSec}}{{.}}s{{else}}-{{end}}</td>
			<td>{{or .Grind "-"}}</td>
			<td class="note">{{.Note}}</td>
		</tr>
	{{end}}
	</tbody>
</table>
</div>
{{else}}
<p class="empty">まだ記録がありません。</p>
{{end}}
{{end}}`)

var signInTmpl = newPageTmpl(`{{define "content"}}
<div class="narrow">
	<h1>Sign In</h1>
	<section class="card">
		<form class="stack" method="post" action="/api/signin">
			<label>ユーザー名<input name="name" autocomplete="username" required></label>
			<label>パスワード<input type="password" name="password" autocomplete="current-password" required></label>
			<button type="submit">ログイン</button>
		</form>
	</section>
</div>
{{end}}`)
