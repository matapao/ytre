package shell

import (
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

// signInText is the sign-in page for AI chats in one language. Where is the
// path to the code in Settings, with the names ui/words.ts gives its parts.
type signInText struct {
	Lang, Title, Asks, Returns, Code, Allow, Deny, AChat string

	Closed, WrongCode, TooMany, Expired       string
	Declined, Busy                            string
	BadRequest, BadAnswer, NotFromPage        string
	NotRegistered, NotVerified, UnknownReturn string
}

// pageLanguage is the language of the pages the server writes itself:
// Bokmål when the browser's first choice is Norwegian, and otherwise English.
func pageLanguage(r *http.Request) string {
	switch al := strings.ToLower(r.Header.Get("Accept-Language")); {
	case strings.HasPrefix(al, "nb"), strings.HasPrefix(al, "no"), strings.HasPrefix(al, "nn"):
		return "nb"
	}
	return "en"
}

var signInTexts = map[string]signInText{
	"en": {
		Lang:          "en",
		Title:         identity.Say("Sign a chat in to {product}"),
		Asks:          identity.Say("asks to make and change apps in {product}."),
		Returns:       "Signed in, it goes back to",
		Code:          identity.Say("The code {product} shows in Settings → Other devices → AI chats → Connect a chat"),
		Allow:         "Sign in",
		Deny:          "Don't sign in",
		AChat:         "A chat",
		Closed:        identity.Say("No connection is open in {product}. Open Settings → Other devices → AI chats → Connect a chat, then enter its code here."),
		WrongCode:     identity.Say("That isn't the code {product} shows."),
		TooMany:       identity.Say("That isn't the code {product} shows, too many times: this connection is closed. Open a new one in {product}."),
		Expired:       "This sign-in has expired. Connect again from the chat.",
		Declined:      "The chat isn't signed in. You can close this page.",
		Busy:          "Too many sign-ins are waiting. Connect again from the chat in a few minutes.",
		BadRequest:    "This sign-in request is malformed. Connect again from the chat.",
		BadAnswer:     "This answer is malformed.",
		NotFromPage:   "This answer didn't come from the sign-in page.",
		NotRegistered: identity.Say("This chat isn't registered here. Connect again from the chat, with a connection open in {product}."),
		NotVerified:   identity.Say("{product} couldn’t verify this chat’s sign-in details. Try connecting again from the chat."),
		UnknownReturn: "The chat's return address isn't one it registered, so this sign-in can't go on.",
	},
	"nb": {
		Lang:          "nb",
		Title:         identity.Say("Logg en chat inn i {product}"),
		Asks:          identity.Say("ber om å lage og endre apper i {product}."),
		Returns:       "Når den er logget inn, går den tilbake til",
		Code:          identity.Say("Koden {product} viser i Innstillinger → Andre enheter → AI-chatter → Koble til en chat"),
		Allow:         "Logg inn",
		Deny:          "Ikke logg inn",
		AChat:         "En chat",
		Closed:        identity.Say("Ingen tilkobling er åpen i {product}. Åpne Innstillinger → Andre enheter → AI-chatter → Koble til en chat, og skriv inn koden derfra her."),
		WrongCode:     identity.Say("Det er ikke koden {product} viser."),
		TooMany:       identity.Say("Det er ikke koden {product} viser, for mange ganger: denne tilkoblingen er lukket. Åpne en ny i {product}."),
		Expired:       "Denne innloggingen er utløpt. Koble til på nytt fra chatten.",
		Declined:      "Chatten er ikke logget inn. Du kan lukke denne siden.",
		Busy:          "For mange innlogginger venter. Koble til på nytt fra chatten om noen minutter.",
		BadRequest:    "Forespørselen om innlogging har feil form. Koble til på nytt fra chatten.",
		BadAnswer:     "Svaret har feil form.",
		NotFromPage:   "Svaret kom ikke fra innloggingssiden.",
		NotRegistered: identity.Say("Denne chatten er ikke registrert her. Koble til på nytt fra chatten, med en tilkobling åpen i {product}."),
		NotVerified:   identity.Say("{product} kunne ikke bekrefte innloggingsdetaljene til denne chatten. Prøv å koble til på nytt fra chatten."),
		UnknownReturn: "Returadressen er ikke en chatten har registrert, så innloggingen kan ikke fortsette.",
	},
}

func signInWords(r *http.Request) signInText { return signInTexts[pageLanguage(r)] }

// chatSignIn is one showing of the page: the chat's request with a place for the
// code, a problem, or both.
type chatSignIn struct {
	Request, Client, Back, Problem string

	Words signInText
	Style template.CSS
}

func signInFor(id string, c clientMeta, redirect, problem string) chatSignIn {
	back := redirect
	if u, err := url.Parse(redirect); err == nil {
		back = u.Host // where it goes, as the specification asks a page to show
	}
	return chatSignIn{Request: id, Client: c.name, Back: back, Problem: problem}
}

var signInPage = template.Must(template.New("sign-in").Parse(`<!doctype html>
<html lang="{{.Words.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Words.Title}}</title>
<style>{{.Style}}</style></head><body><main>
<h1>{{.Words.Title}}</h1>
{{if .Problem}}<p class="problem" role="alert">{{.Problem}}</p>{{end}}
{{if .Request}}
<p><strong>{{or .Client .Words.AChat}}</strong> {{.Words.Asks}} {{.Words.Returns}} <strong>{{.Back}}</strong>.</p>
<form method="post" action="` + authorizePath + `">
<input type="hidden" name="request" value="{{.Request}}">
<label for="code">{{.Words.Code}}</label>
<input id="code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" placeholder="000 000" autofocus>
<div class="actions"><button name="action" value="allow" class="primary">{{.Words.Allow}}</button>
<button name="action" value="deny">{{.Words.Deny}}</button></div>
</form>{{end}}
</main></body></html>`))

const signInStyle = `body{margin:0;font:16px/1.5 system-ui,sans-serif;color:#1d1d1f;background:#fbfbfd}main{max-width:28rem;margin:10vh auto;padding:0 1rem}h1{font-size:1.3rem}label{display:block;margin:1rem 0 .4rem;color:#555;font-size:.9rem}input{font:inherit;font-size:1.4rem;letter-spacing:.15em;padding:.5rem .7rem;width:9rem;border:1px solid #bbb;border-radius:8px}.actions{margin-top:1.2rem;display:flex;gap:.6rem}button{font:inherit;padding:.55rem 1rem;border-radius:8px;border:1px solid #bbb;background:#fff}button.primary{background:#1d1d1f;color:#fff;border-color:#1d1d1f}.problem{color:#b3261e}@media(prefers-color-scheme:dark){body{background:#17181b;color:#ececf1}button{background:#25262b;color:#ececf1}button.primary{background:#ececf1;color:#17181b}}`

// showSignIn writes the page: no script, its one style by hash, posting only
// to itself and going on only to the chat's address; never in a frame.
func showSignIn(w http.ResponseWriter, r *http.Request, status int, back string, page chatSignIn) {
	var postsTo []string
	if u, err := url.Parse(back); err == nil && u.Host != "" {
		postsTo = append(postsTo, u.Scheme+"://"+u.Host) // the redirect after the post goes there
	}
	h := w.Header()
	// The browser's form POST keeps its Origin, and no referrer discloses
	// the authorization request.
	web.SignInPage(h, signInStyle, postsTo...)
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	page.Words, page.Style = signInWords(r), template.CSS(signInStyle)
	if err := signInPage.Execute(w, page); err != nil {
		slog.Warn("sign-in page", "err", err)
	}
}
