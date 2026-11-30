package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	sdsocket "github.com/jsol/sd_socket"

	dgo "github.com/dgraph-io/dgo/v250"
	"github.com/dgraph-io/dgo/v250/protos/api"
	dgraphite "github.com/jsol/dgraphite/graphite"

	"github.com/fsnotify/fsnotify"

	_ "github.com/go-sql-driver/mysql"
)

type application struct {
	auth struct {
		username [32]byte
		password [32]byte
	}
	spotify_cred struct {
		key    string
		secret string
	}
	port         int
	sp           *Spotify
	db           *dgraphite.Dgraph
	templates    *template.Template
	debug        bool
	StaticPath   string
	TemplatePath string
}

type DGraphLink struct {
	Id   string `json:"uid,omitempty"`
	Text string `json:"text"`
	Href string `json:"href"`
}

type DGraphArtist struct {
	Id           int64           `json:"oldId"`
	Uid          string          `json:"uid,omitempty"`
	Name         string          `json:"name"`
	Presentation string          `json:"text"`
	Pic          string          `json:"pic"`
	Pictext      string          `json:"picText"`
	Content      []DGraphContent `json:"content"`
	NumContent   int             `json:"num_content"`
	Link         []DGraphLink    `json:"link"`
	DType        string          `json:"dgraph.type,omitempty"`
}

type DGraphContributor struct {
	Id           int64           `json:"oldId"`
	Uid          string          `json:"uid,omitempty"`
	Name         string          `json:"name"`
	Presentation string          `json:"text"`
	Pic          string          `json:"pic"`
	Pictext      string          `json:"picText"`
	DType        string          `json:"dgraph.type,omitempty"`
	Content      []DGraphContent `json:"content"`
}

type DGraphLabel struct {
	Uid     string          `json:"uid,omitempty"`
	Name    string          `json:"name"`
	DType   string          `json:"dgraph.type,omitempty"`
	Content []DGraphContent `json:"content"`
}

type DGraphContent struct {
	Id          string              `json:"oldId"`
	Uid         string              `json:"uid,omitempty"`
	Name        string              `json:"name"`
	Text        string              `json:"text"`
	LeadInText  string              `json:"lead_in_text"`
	Label       []DGraphLabel       `json:"label"`
	CreatedAt   string              `json:"created_at"`
	PublishedAt string              `json:"published_at"`
	WrittenBy   []DGraphContributor `json:"written_by"`
	Artist      []DGraphArtist      `json:"artist"`
	Spotify     string              `json:"spotify"`
	Pic         string              `json:"pic"`
	Pictext     string              `json:"picText"`
	ViewCount   int                 `json:"view_count"`
	Type        string              `json:"type"`
	DType       string              `json:"dgraph.type,omitempty"`
	Content     []DGraphContent
}

type DGraphStats struct {
	Uid       string              `json:"uid,omitempty"`
	Name      string              `json:"name"`
	WrittenBy []DGraphContributor `json:"written_by"`
	Artist    []DGraphArtist      `json:"artist"`
	Pic       string              `json:"pic"`
	ReadCount int                 `json:"read_count"`
	ViewCount int                 `json:"view_count"`
	Type      string              `json:"type"`
	DType     string              `json:"dgraph.type,omitempty"`
}

type Counter struct {
	Name      string `json:"name"`
	Uid       string `json:"uid"`
	ReadCount int64  `json:"read_count"`
}

type Random struct {
	Uid       string `json:"uid"`
	Random    int    `json:"random"`
	ViewCount int    `json:"view_count"`
}

type StatsResponse struct {
	Stats []DGraphStats `json:"content"`
}

type CounterResponse struct {
	Counter []Counter `json:"counter"`
}

type ArtistResponse struct {
	Artist []DGraphArtist `json:"artist"`
}

type ContentResponse struct {
	Content []DGraphContent `json:"content"`
	Extra   []DGraphContent `json:"extra"`
	Rootsy  []DGraphLabel   `json:"rootsy"`
}
type ExtraContent struct {
	Uid        string `json:"uid,omitempty"`
	Name       string `json:"name"`
	Url        string `json:"url"`
	LeadInText string `json:"lead_in_text"`
	Pic        string `json:"pic"`
	Type       string `json:"type"`
	TypeText   string `json:"type_text"`
	WrittenBy  string `json:"written_by"`
}

type UpdateSpotify struct {
	Uid     string `json:"uid"`
	Spotify string `json:"spotify"`
}

type PrintSpotify struct {
	Name    string
	Artist  string
	Id      string
	OldId   string
	Image   string
	Options []SpotifyOption
}

func clearMarkers(input string) string {
	input = regexp.MustCompile(`\[.*\]`).ReplaceAllString(input, "")
	input = regexp.MustCompile(`\"(.*?)\"`).ReplaceAllString(input, "»$1«")
	input = regexp.MustCompile(`”(.*?)”`).ReplaceAllString(input, "»$1«")
	input = regexp.MustCompile(`<94>(.*?)<94>`).ReplaceAllString(input, "»$1«")

	return input
}

func escapeText(input string) template.HTML {
	input = regexp.MustCompile(`\"(.*?)\"`).ReplaceAllString(input, "»$1«")
	input = regexp.MustCompile(`”(.*?)”`).ReplaceAllString(input, "»$1«")
	input = regexp.MustCompile(`<94>(.*?)<94>`).ReplaceAllString(input, "»$1«")
	input = template.HTMLEscapeString(input)
	input = regexp.MustCompile(`\n`).ReplaceAllString(input, "<br>")
	input = regexp.MustCompile(`\[b\](.*?)\[/b\]`).ReplaceAllString(input, "<b>$1</b>")
	input = regexp.MustCompile(`\[i\](.*?)\[/i\]`).ReplaceAllString(input, "<i>$1</i>")
	input = regexp.MustCompile(`\[url http://youtu.be/(.*?)\](.*?)\[/url\]`).ReplaceAllString(input, "<br clear='all'><center><iframe width='420' height='315' src='http://www.youtube.com/embed/$1?rel=0' frameborder='0' allowfullscreen></iframe></center>")
	input = regexp.MustCompile(`\[http://www.rootsy.nu/(.*?)\]`).ReplaceAllString(input, "<a href='$1'>www.rootsy.nu/$1</a>")
	input = regexp.MustCompile(`\[http://(.*?)\]`).ReplaceAllString(input, "<a href='http://$1' target='_blank'>$1</a>")
	input = regexp.MustCompile(`\[url http://www.rootsy.nu/(.*?)\](.*?)\[/url\]`).ReplaceAllString(input, "<a href='http://www.rootsy.nu/$1'>$2</a>")
	input = regexp.MustCompile(`\[url (.*?)\](.*?)\[/url\]`).ReplaceAllString(input, "<a href='$1' target='_blank'>$2</a>")
	input = regexp.MustCompile(`\[img ([^ ]*?)\]`).ReplaceAllString(input, "<img src='http://files.rootsy.nu/rpb/extra/$1'>")
	input = regexp.MustCompile(`\[img ([^ ]*?) (.*?)]`).ReplaceAllString(input, "<img src='http://files.rootsy.nu/rpb/extra/$1' TITLE='$2'>")
	/**


		v $replacements[] = "<br clear='all'><center><iframe width='420' height='315' src='http://www.youtube.com/embed/$1?rel=0' frameborder='0' allowfullscreen></iframe></center>";
	        $replacements[] = "<a href='\$1'>www.rootsy.nu/\$1</a>";
	        $replacements[] = "<a href='http://\$1' target='_blank'>\$1</a>";
	        $replacements[] = "<a href='http://www.rootsy.nu/\$1'>\$2</a>";
	        $replacements[] = "<a href='\$1' target='_blank'>\$2</a>";
	        $replacements[] = "<img src='http://www.rootsy.nu/bilder/extra/\$1' id='bild2'>";
	        $replacements[] = "<img src='http://www.rootsy.nu/bilder/extra/\$1' id='bild2' TITLE='$2'>";
	        $replacements[] = "»$1«";
	        $replacements[] = "»$1«";

			       $patterns[] = "|\[url http://youtu.be/(.*?)\](.*?)\[/url\]|s";
		        $patterns[] = "|\[http://www.rootsy.nu/(.*?)\]|s";
		        $patterns[] = "|\[http://(.*?)\]|s";
		        $patterns[] = "|\[url http://www.rootsy.nu/(.*?)\](.*?)\[/url\]|s";
		        $patterns[] = "|\[url (.*?)\](.*?)\[/url\]|s";
		        $patterns[] = "|\[img ([^ ]*?)\]|s";
		        $patterns[] = "|\[img ([^ ]*?) (.*?)]|s";
		        $patterns[] = "|\"(.*?)\"|s";
		        $patterns[] = "|<94>(.*?)<94>|s";

	*/
	return template.HTML(input)
}

func artistNames(list []DGraphArtist) string {

	var names []string

	for _, a := range list {
		names = append(names, a.Name)
	}

	return strings.Join(names, " & ")
}
func toUrl(name string) string {
	return regexp.MustCompile(`[^a-zA-Z0-9]+`).ReplaceAllString(name, "")
}

func typeText(name string) string {
	switch name {
	case "review":
		return "Recension"
	case "article":
		return "Artikel"
	case "chart":
		return "Toplista"
	case "pitch":
		return "Tips"
	default:
		return name
	}
}

func (app *application) printStart(wr io.Writer, ctx context.Context) {

	dg := app.db.Dgraph

	q := `query Content {
	rootsy(func:eq(name, "rootsy")){
	  uid
	  name
	  content:~label ( orderasc:read_count, orderasc:random, first: 5){
		  name
			  lead_in_text
			  type
			  uid
			  pic
			  published_at
			  artist {
				  name
			  }
			  written_by {
				  name
			  }
	}
	}
			  extra(func:has(read_count), orderasc:read_count, orderasc:random, first: 15) @filter(type(Content)) {
			  name
			  lead_in_text
			  type
			  uid
			  pic
			  published_at
			  artist {
				  name
			  }
			  written_by {
				  name
			  }
			}
		}`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.Query(ctx, q)
	if err != nil {

		panic(err.Error())
	}

	var resp ContentResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	startContent := []DGraphContent{}
	pickContent("", &startContent, resp.Extra, 16)
	pickContent("", &startContent, resp.Rootsy[0].Content, 24)
	updateRandom(startContent, dg, ctx)

	rand.Shuffle(len(startContent), func(i, j int) {
		startContent[i], startContent[j] = startContent[j], startContent[i]
	})

	app.executeTemplate(wr, "start", startContent)
}

func (app *application) printSearch(search string, wr io.Writer, ctx context.Context) {

	dg := app.db.Dgraph

	q := `query Search ($terms: string){
		Content(func:allofterms(name, $terms), first: 20)  @filter(type(Content)){
		  	name
			lead_in_text
			type
			uid
			pic
			published_at
			artist {
				name
			}
			written_by {
				name
			}
		}
	}`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.QueryWithVars(ctx, q, map[string]string{"$terms": search})
	if err != nil {

		panic(err.Error())
	}

	var resp ContentResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	app.executeTemplate(wr, "search", resp.Content)
}

func (app *application) executeTemplate(wr io.Writer, name string, content any) {

	err := app.templates.ExecuteTemplate(wr, name, content)
	if err != nil {
		fmt.Println(err)
	}
}

func (app *application) apiExtraContent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	dg := app.db.Dgraph

	q := `query Content {
		extra(func:has(read_count), orderasc:read_count,orderasc:view_count, orderasc:random, first: 15) @filter(type(Content)) {
			name
			lead_in_text
			type
			uid
			pic
			published_at
			artist {
				name
			}
			written_by {
				name
			}
	  	}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.Query(ctx, q)
	if err != nil {

		panic(err.Error())
	}

	var resp ContentResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	updateRandom(resp.Extra, dg, ctx)
	w.Header().Set("Content-Type", "application/json")
	list := []ExtraContent{}
	for _, c := range resp.Extra {
		list = append(list, ExtraContent{
			Name:       c.Name,
			Uid:        c.Uid,
			Url:        fmt.Sprintf("/content/%s/%s", c.Uid, toUrl(c.Name)),
			LeadInText: string(clearMarkers(c.LeadInText)),
			Pic:        c.Pic,
			Type:       c.Type,
			TypeText:   typeText(c.Type),
			WrittenBy:  c.WrittenBy[0].Name,
		})
	}

	pb, err := json.Marshal(list)
	w.Write(pb)
}

// printContent renders a content page; it returns false, writing nothing, if
// no content has this uid.
func (app *application) printContent(uid string, wr io.Writer, ctx context.Context) bool {

	dg := app.db.Dgraph

	q := `query Content($terms: string) {
		extra(func:has(read_count), orderasc:read_count, orderasc:random, first: 15) @filter(type(Content)) {
			name
			lead_in_text
			type
			uid
			pic
			published_at
			artist {
				name
			}
			written_by {
				name
			}
	  	}
		content(func: uid($terms)) @filter(type(Content)) {
			uid
		   	name
		   	text
		  	type
		  	pic
		  	published_at
		  	spotify
		  	artist{
				name
				uid
				pic
				num_content: count(~artist)
				content: ~artist  (first:10, orderasc:read_count, orderasc:random){
					name
					lead_in_text
					type
					uid
					pic
					published_at
					artist {
						name
					}
					written_by {
						name
					}
				}
			}
			written_by {
				name
				content: ~written_by (first:10, orderasc:read_count, orderasc:random){
					name
					lead_in_text
					type
					uid
					pic
					published_at
					artist {
						name
					}
					written_by {
						name
					}
				 }
			}
			label {
				name
				content: ~label (first:10, orderasc:read_count,  orderasc:random){
					name
					lead_in_text
					type
					uid
					pic
					published_at
					artist {
						name
					}
					written_by {
						name
					}
				}
			}
		}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.QueryWithVars(ctx, q, map[string]string{"$terms": uid})
	if err != nil {

		panic(err.Error())
	}

	var resp ContentResponse

	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	if len(resp.Content) == 0 {
		return false
	}
	c := resp.Content[0]
	for _, l := range c.Label {
		pickContent(c.Uid, &c.Content, l.Content, 6)
	}

	for _, l := range c.Artist {
		pickContent(c.Uid, &c.Content, l.Content, 10)

	}
	for _, l := range c.WrittenBy {
		pickContent(c.Uid, &c.Content, l.Content, 14)
	}

	pickContent(c.Uid, &c.Content, resp.Extra, 16)

	rand.Shuffle(len(c.Content), func(i, j int) {
		c.Content[i], c.Content[j] = c.Content[j], c.Content[i]
	})

	updateRandom(c.Content, dg, ctx)

	if c.Spotify == "x" {
		c.Spotify = ""
	}

	app.executeTemplate(wr, "content", c)
	return true
}

// printArtist renders an artist page; it returns false, writing nothing, if
// no artist has this uid.
func (app *application) printArtist(uid string, wr io.Writer, ctx context.Context) bool {

	dg := app.db.Dgraph

	q := `query Artist($terms: string) {
		artist(func: uid($terms)) @filter(type(Artist)) {
			uid
		   	name
		   	text
		  	pic
			link {
				text
				href
			}
			  content: ~artist{
				name
			   	lead_in_text
			   	type
			   	uid
			   	pic
			   	published_at
			   	artist {
				   name
			    }
				written_by {
				   name
			    }
		   }
		}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.QueryWithVars(ctx, q, map[string]string{"$terms": uid})
	if err != nil {

		panic(err.Error())
	}

	var resp ArtistResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	if len(resp.Artist) == 0 {
		return false
	}
	app.executeTemplate(wr, "artist", resp.Artist[0])
	return true
}

func hasContent(haystack *[]DGraphContent, needle string) bool {
	for _, c := range *haystack {
		if c.Uid == needle {
			return true
		}
	}
	return false
}

func pickContent(current string, existing *[]DGraphContent, candidates []DGraphContent, wanted int) {

	num := wanted - len(*existing)
	for i := 0; i < num && i < len(candidates); i++ {

		if candidates[i].Uid == current {
			continue
		}
		if hasContent(existing, candidates[i].Uid) {
			continue
		}
		*existing = append(*existing, candidates[i])
	}
}

func (app *application) handler(w http.ResponseWriter, r *http.Request) {

	parts := strings.SplitN(r.URL.Path, "/", 4)
	if len(parts) >= 3 {
		switch parts[1] {
		case "artist", "content":
			id := parts[2]
			if !uidPattern.MatchString(id) {
				// e.g. /artist/3555-ben-watt from an older version of the site
				app.redirectLegacy(parts[1], id, w, r)
				return
			}
			found := false
			if parts[1] == "artist" {
				found = app.printArtist(id, w, r.Context())
			} else {
				found = app.printContent(id, w, r.Context())
			}
			if !found {
				app.notFound(w, r)
			}
		case "search":
			app.printSearch(strings.Join(r.URL.Query()["terms"], " "), w, r.Context())
		default:
			app.printStart(w, r.Context())
		}
	} else {
		app.printStart(w, r.Context())
	}

	if app.debug {
		script := `<script>
	const refresher = new EventSource("/sse")
	refresher.onmessage = (event) => {
		console.log("Event handler called!", event.data)
		if (event.data == "reload") {
			location.reload()
		}
	}
	</script>`
		w.Write([]byte(script))
	}
}

func (app *application) readCounter(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(r.URL.Path, "/", 5)
	if len(parts) < 4 {
		return
	}
	// Both values are written into an N-Quad mutation: accept only the exact
	// formats the site itself sends (content.tmpl), never anything else.
	if !uidPattern.MatchString(parts[2]) || !uuidPattern.MatchString(parts[3]) {
		http.NotFound(w, r)
		return
	}
	app.updateCounter(parts[2], parts[3], r.Context())
}

func (app *application) sse(w http.ResponseWriter, r *http.Request) {

	fmt.Println("new SSE")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(200)

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		panic(err)
	}

	defer watcher.Close()

	err = watcher.Add(app.TemplatePath)
	if err != nil {
		panic(err)
	}
	err = watcher.Add(app.StaticPath)
	if err != nil {
		panic(err)
	}
	w.Write([]byte("data: hello\n\n"))
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	for {
		select {
		case ev, ok := <-watcher.Events:
			if !ok {
				fmt.Println("Exit watcher 1")
				return
			}
			if ev.Has(fsnotify.Write) {
				tmp, err := template.New("rootsy").Funcs(template.FuncMap{"escapeText": escapeText, "clearMarkers": clearMarkers, "artistsNames": artistNames, "toUrl": toUrl, "typeText": typeText}).ParseGlob(app.TemplatePath + "/*.tmpl")
				//t, err := template.ParseGlob("templates/*.tmpl")

				if err != nil {
					fmt.Println(err)
				} else {
					app.templates = tmp
					w.Write([]byte("data: reload\n\n"))
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
					fmt.Println("Got event, sending...")
				}

			}
		case err, ok := <-watcher.Errors:
			if !ok {
				fmt.Println("Exit watcher 2")
				return
			}
			panic(err)
		case <-r.Context().Done():
			fmt.Println("Exit watcher 3")
			return
		}

	}

}

func updateRandom(content []DGraphContent, dg *dgo.Dgraph, ctx context.Context) {
	update := []Random{}

	for _, c := range content {
		r := Random{}
		r.Uid = c.Uid
		r.Random = rand.Intn(1000)
		r.ViewCount = c.ViewCount + 1
		update = append(update, r)
	}

	pb, err := json.Marshal(update)
	// Check error
	if err != nil {
		panic(err.Error())
	}

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	mu := &api.Mutation{
		SetJson:   pb,
		CommitNow: true,
	}

	_, err = txn.Mutate(ctx, mu)
	if err != nil {
		fmt.Println(err)
	}
}

func (app *application) updateCounter(uid, uuid string, ctx context.Context) {

	dg := app.db.Dgraph

	q := `query CounterQuery($terms: string) {
		counter (func: uid($terms)) @filter(type(Content)) {
			uid
			name
		  	read_count
		}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.QueryWithVars(ctx, q, map[string]string{"$terms": uid})
	if err != nil {

		panic(err.Error())
	}

	var resp CounterResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	if len(resp.Counter) != 1 {
		return
	}

	item := resp.Counter[0]

	item.ReadCount++

	pb, err := json.Marshal(item)
	// Check error
	if err != nil {
		panic(err.Error())
	}

	mu := &api.Mutation{
		SetJson:   pb,
		CommitNow: true,
	}

	_, err = txn.Mutate(ctx, mu)
	if err != nil {
		fmt.Println(err)
	}

	txn = dg.NewTxn()
	defer txn.Discard(ctx)
	ts := time.Now().Format(time.RFC3339)

	q = `query Viewer($terms: string){
		Q(func:eq(uuid, $terms)) {
			v as uid
		}
	}`
	mu = &api.Mutation{
		SetNquads: []byte(`uid(v) <uuid> "` + uuid + `" .
		uid(v) <dgraph.type> "Viewer" .
		uid(v) <content> <` + uid + `> (time=` + ts + `) .`),
	}

	req := &api.Request{
		Query:     q,
		Mutations: []*api.Mutation{mu},
		Vars:      map[string]string{"$terms": uuid},
		CommitNow: true,
	}
	_, err = txn.Do(ctx, req)
	if err != nil {
		fmt.Println(err)
	}
}

func UpdateSpotifyUrl(uid, url string, dg *dgo.Dgraph, ctx context.Context) {
	update := UpdateSpotify{
		Uid:     uid,
		Spotify: url,
	}
	pb, err := json.Marshal(update)
	// Check error
	if err != nil {
		panic(err.Error())
	}

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	mu := &api.Mutation{
		SetJson:   pb,
		CommitNow: true,
	}

	_, err = txn.Mutate(ctx, mu)
	if err != nil {
		fmt.Println(err)
	}
}

func saveSpotify(oldid, url string) {
	f, err := os.OpenFile("spotify.tab",
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Println(err)
	}
	defer f.Close()
	if _, err := f.WriteString(fmt.Sprintf("%s\t%s\n", oldid, url)); err != nil {
		log.Println(err)
	}
}

func (app *application) spotify(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	dg := app.db.Dgraph

	id := r.PostFormValue("id")

	if app.sp == nil {
		var err error
		app.sp, err = NewSpotify(app.spotify_cred.key, app.spotify_cred.secret)
		if err != nil {
			log.Fatalln("Error setting up spotify:", err)
		}
	}

	if id != "" {
		saveSpotify(r.PostFormValue("oldid"), r.PostFormValue("url"))
		UpdateSpotifyUrl(id, r.PostFormValue("url"), dg, ctx)
	}

	q := `query SpotifyQuery {
		content (func: eq(spotify, "x"), first: 1) @filter(type(Content) AND NOT eq(type, "article")) {
			uid
			oldId
			pic
			name: album
      		artist {
        		name
      		}
		}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.Query(ctx, q)
	if err != nil {
		panic(err.Error())
	}

	var resp ContentResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	if len(resp.Content) != 1 {
		return
	}

	artistName := "No artist"
	if len(resp.Content) > 0 && len(resp.Content[0].Artist) > 0 {
		artistName = resp.Content[0].Artist[0].Name
	}
	album := resp.Content[0].Name

	opts, err := app.sp.Search(strings.TrimSuffix(strings.TrimSuffix(artistName, ", The"), ", the"), album)

	if err != nil {
		fmt.Printf("Error searching Spotify: %v", err)
	}
	item := PrintSpotify{
		Name:    album,
		Artist:  artistName,
		Id:      resp.Content[0].Uid,
		OldId:   resp.Content[0].Id,
		Image:   resp.Content[0].Pic,
		Options: opts,
	}

	app.executeTemplate(w, "spotify", item)
}

func (app *application) stats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	dg := app.db.Dgraph

	q := `query StatsQuery {
    		content (func: has(read_count), orderdesc:read_count, first: 50) @filter(type(Content)) {
        name
        pic
    read_count
    view_count
    written_by {
			name
    }
    artist{
	    name
    }
		}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.Query(ctx, q)
	if err != nil {
		panic(err.Error())
	}

	var resp StatsResponse

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	app.executeTemplate(w, "stats", resp.Stats)
}

func (app *application) handleOldContent(prefix, cat string, w http.ResponseWriter, r *http.Request) {

	id := r.URL.Query()["id"]

	if len(id) != 1 {
		return
	}

	ctx := r.Context()

	dg := app.db.Dgraph

	q := `query OldContent($terms: string) {
		content (func: eq(oldId, $terms)) {
			uid
			name
		}
	  }`

	txn := dg.NewTxn()
	defer txn.Discard(ctx)

	res, err := txn.QueryWithVars(ctx, q, map[string]string{"$terms": fmt.Sprintf("%s-%s", prefix, id[0])})
	if err != nil {

		panic(err.Error())
	}

	var resp DGraphContent

	//fmt.Println(string(res.Json))
	err = json.Unmarshal(res.Json, &resp)

	if err != nil {
		panic(err)
	}

	if len(resp.Content) != 1 {
		return
	}

	http.Redirect(w, r, fmt.Sprintf("https://www.rootsy.nu/%s/%s/%s", cat, resp.Content[0].Uid, toUrl(resp.Content[0].Name)), 301)
}

func (app *application) handleOldReview(w http.ResponseWriter, r *http.Request) {
	app.handleOldContent("r", "content", w, r)
}

func (app *application) handleOldArticle(w http.ResponseWriter, r *http.Request) {
	app.handleOldContent("f", "content", w, r)
}
func (app *application) handleOldArtist(w http.ResponseWriter, r *http.Request) {
	app.handleOldContent("a", "artist", w, r)
}

func (app *application) basicAuth(next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if ok {
			usernameHash := sha256.Sum256([]byte(username))
			passwordHash := sha256.Sum256([]byte(password))

			usernameMatch := (subtle.ConstantTimeCompare(usernameHash[:], app.auth.username[:]) == 1)
			passwordMatch := (subtle.ConstantTimeCompare(passwordHash[:], app.auth.password[:]) == 1)

			if usernameMatch && passwordMatch {
				next.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("WWW-Authenticate", `Basic realm="restricted", charset="UTF-8"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}

func (app *application) favicon(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, app.StaticPath+"/favicon.ico")
}

func main() {
	app := new(application)
	app.port = 9090

	user := os.Getenv("AUTH_USERNAME")
	password := os.Getenv("AUTH_PASSWORD")
	root_path := os.Getenv("STATIC_PATH")
	dgraphDir := os.Getenv("DGRAPH_DIR")

	if user == "" {
		log.Fatal("basic auth username must be provided")
	}

	if password == "" {
		log.Fatal("basic auth password must be provided")
	}

	if dgraphDir == "" {
		log.Fatal("DGRAPH_DIR (embedded Dgraph data directory) must be provided")
	}

	app.StaticPath = root_path + "static"
	app.TemplatePath = root_path + "templates"

	app.auth.username = sha256.Sum256([]byte(user))
	app.auth.password = sha256.Sum256([]byte(password))

	app.spotify_cred.key = os.Getenv("SPOTIFY_KEY")
	app.spotify_cred.secret = os.Getenv("SPOTIFY_SECRET")

	if app.spotify_cred.key == "" {
		log.Fatal("spotify key must be provided")
	}

	if app.spotify_cred.secret == "" {
		log.Fatal("spotify secret must be provided")
	}

	var err error
	log.Println("Opening embedded dgraph at " + dgraphDir)
	app.db, err = dgraphite.Open(dgraphDir)
	if err != nil {
		log.Fatalf("Opening dgraph at %s: %v", dgraphDir, err)
	}
	defer app.db.Close()
	if err := checkSchema(context.Background(), app.db, dgraphDir); err != nil {
		// Keep serving (static files work), but say clearly why pages fail.
		log.Printf("WARNING: %v", err)
	}

	log.Println("Parsing templates")
	app.templates, err = template.New("rootsy").Funcs(template.FuncMap{"escapeText": escapeText, "clearMarkers": clearMarkers, "artistsNames": artistNames, "toUrl": toUrl, "typeText": typeText}).ParseGlob(app.TemplatePath + "/*.tmpl")
	//t, err := template.ParseGlob("templates/*.tmpl")

	if err != nil {
		panic(err)
	}

	if app.debug {
		http.HandleFunc("/sse", app.sse)
	}

	log.Println("Serving static files")
	http.HandleFunc("/favicon.ico", app.favicon)
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(app.StaticPath))))
	http.HandleFunc("/read/", app.readCounter)
	http.HandleFunc("/spotify", app.basicAuth(app.spotify))
	http.HandleFunc("/stats", app.basicAuth(app.stats))
	http.HandleFunc("/api/content/extra", app.apiExtraContent)
	http.HandleFunc("/recension.php", app.handleOldReview)
	http.HandleFunc("/artikel.php", app.handleOldArticle)
	http.HandleFunc("/artist.php", app.handleOldArtist)

	http.HandleFunc("/", app.handler)
	log.Println("Starting server")

	l, err := sdsocket.Listener() // fd 3 from systemd, else LISTEN_PORT
	if err != nil {
		log.Fatal(err)
	}
	// Serves until SIGTERM/SIGINT, then drains in-flight requests for up to 10s.
	err = sdsocket.Serve(&http.Server{Handler: recoverer(http.DefaultServeMux)}, l, 10*time.Second)
	switch {
	case err == nil:
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, sdsocket.ErrForcedShutdown):
		// Stop was requested; an unclean drain is not a service failure.
		log.Printf("HTTP shutdown: %v", err)
	default:
		app.db.Close()
		log.Fatalf("HTTP server: %v", err)
	}
	// Deferred app.db.Close() runs now that the server has stopped.
	log.Println("Server done")

}

// requiredPredicates are used by the site's queries (sorting and lookups).
var requiredPredicates = []string{"name", "read_count", "random"}

// checkSchema reports predicates the queries need but the database has no
// schema for. That means the data was never imported: queries then fail,
// e.g. "Cannot sort attribute read_count of type object".
func checkSchema(ctx context.Context, db *dgraphite.Dgraph, dir string) error {
	res, err := db.NewReadOnlyTxn().Query(ctx,
		"schema(pred: ["+strings.Join(requiredPredicates, ", ")+"]) { type }")
	if err != nil {
		return fmt.Errorf("reading the schema of %s: %w", dir, err)
	}
	var schema struct {
		Schema []struct {
			Predicate string `json:"predicate"`
		} `json:"schema"`
	}
	if err := json.Unmarshal(res.Json, &schema); err != nil {
		return fmt.Errorf("reading the schema of %s: %w", dir, err)
	}
	have := map[string]bool{}
	for _, p := range schema.Schema {
		have[p.Predicate] = true
	}
	var missing []string
	for _, p := range requiredPredicates {
		if !have[p] {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("the database in %s has no schema for %s: it looks empty or "+
			"not imported (load an export with `dgraphite import`); pages will fail until then",
			dir, strings.Join(missing, ", "))
	}
	return nil
}

// recoverer turns a panicking handler (the query code panics on errors) into
// a 500 response and a one-line log entry, instead of a stack trace and a
// dropped connection.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tw := &trackingWriter{ResponseWriter: w}
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec) // deliberate abort: let net/http handle it
			}
			log.Printf("error: %s %s: %v", r.Method, r.URL.Path, rec)
			if !tw.wrote {
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(tw, r)
	})
}

// trackingWriter records whether a response has started, so the recoverer
// only sends an error status when it still can.
type trackingWriter struct {
	http.ResponseWriter
	wrote bool
}

func (t *trackingWriter) WriteHeader(code int) {
	t.wrote = true
	t.ResponseWriter.WriteHeader(code)
}

func (t *trackingWriter) Write(b []byte) (int, error) {
	t.wrote = true
	return t.ResponseWriter.Write(b)
}

// Flush keeps streaming (the /sse endpoint) working through the wrapper.
func (t *trackingWriter) Flush() {
	if f, ok := t.ResponseWriter.(http.Flusher); ok {
		t.wrote = true
		f.Flush()
	}
}

func (t *trackingWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }

var (
	// Dgraph uids as the site uses them in links: /artist/0x1a25/WattBen
	uidPattern = regexp.MustCompile(`^0x[0-9a-f]+$`)
	// crypto.randomUUID(), sent by content.tmpl to count reads
	uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// Links from an older version of the site: /artist/3555-ben-watt
	legacyPattern = regexp.MustCompile(`^[0-9]+-([a-z0-9]+(?:-[a-z0-9]+)*)$`)
)

// notFound answers 404 with the start page, so visitors can carry on.
func (app *application) notFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	app.printStart(w, r.Context())
}

// redirectLegacy sends links in an old format (/artist/3555-ben-watt) to the
// current address when the words after the number name exactly one artist
// (or content, for /content/...). Anything else gets a 404.
func (app *application) redirectLegacy(kind, id string, w http.ResponseWriter, r *http.Request) {
	m := legacyPattern.FindStringSubmatch(id)
	if m == nil {
		app.notFound(w, r)
		return
	}
	typ := "Artist"
	if kind == "content" {
		typ = "Content"
	}
	q := `query Legacy($words: string) {
		match(func: allofterms(name, $words), first: 2) @filter(type(` + typ + `)) {
			uid
			name
		}
	}`
	txn := app.db.Dgraph.NewReadOnlyTxn()
	defer txn.Discard(r.Context())
	res, err := txn.QueryWithVars(r.Context(), q,
		map[string]string{"$words": strings.ReplaceAll(m[1], "-", " ")})
	if err != nil {
		panic(err.Error())
	}
	var resp struct {
		Match []struct {
			Uid  string `json:"uid"`
			Name string `json:"name"`
		} `json:"match"`
	}
	if err := json.Unmarshal(res.Json, &resp); err != nil {
		panic(err)
	}
	if len(resp.Match) != 1 {
		app.notFound(w, r)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/%s/%s/%s", kind, resp.Match[0].Uid, toUrl(resp.Match[0].Name)),
		http.StatusMovedPermanently)
}
