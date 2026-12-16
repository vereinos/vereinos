package dataexport

import (
	"fmt"
	"html/template"
	"io"
	"time"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// reportData is what bericht.html and report.html show.
type reportData struct {
	Club      Club
	Person    string
	Created   time.Time
	NoAccount bool
	Core      *records.Doc
	// CoreStatus is the worst state of the sections.
	CoreStatus string
	Sections   []sectionPart
	Modules    []modulePart
}

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"t":       func(lang, key string) string { return i18n.T(lang, textPrefix+key, nil) },
	"label":   func(lang, key string) string { return enumText(lang, "count.", key) },
	"enum":    enumText,
	"records": recordsOf,
	"of":      func(name string) []string { return sectionRecords[name] },
	"tv":      textWith,
	"in":      func(lang string, t records.Text) string { return t.In(lang) },
	"name":    moduleName,
	"part":    partName,
	"pair": func(lang string, d *records.Doc) recordsCtx {
		return recordsCtx{Lang: lang, Doc: d, V2: d.Contract == vosconform.RecordsV2}
	},
	"date": func(lang string, t time.Time) string {
		if lang == "en" {
			return t.UTC().Format("2 January 2006, 15:04 UTC")
		}
		return t.UTC().Format("02.01.2006, 15:04 UTC")
	},
}).Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>{{t .Lang "title"}}</title>
<style>
body{font-family:system-ui,sans-serif;line-height:1.5;max-width:52rem;margin:0 auto;padding:1.5rem;color:#1b1b1f;background:#fff}
h1{font-size:1.6rem;margin:0 0 .25rem}h2{font-size:1.25rem;margin:2rem 0 .5rem;border-bottom:1px solid #c4c6d0;padding-bottom:.25rem}h3{font-size:1.05rem;margin:1.25rem 0 .5rem}
table{border-collapse:collapse;width:100%;margin:.5rem 0}th,td{border:1px solid #c4c6d0;padding:.35rem .5rem;text-align:left;vertical-align:top}th{background:#f1f0f4}
dl{display:grid;grid-template-columns:max-content 1fr;gap:.25rem 1rem;margin:0}dt{font-weight:600}dd{margin:0}
.record{border:1px solid #c4c6d0;border-radius:.5rem;padding:.75rem;margin:.5rem 0;break-inside:avoid}
.transfer{margin:0 0 .5rem}.transfer:last-child{margin:0}
.note{background:#f1f0f4;border-left:4px solid #45464f;padding:.5rem .75rem}code{overflow-wrap:anywhere}
@media print{body{padding:0;max-width:none}h2{break-after:avoid}}
</style>
</head>
<body>
<h1>{{t .Lang "title"}}</h1>
<p>{{t .Lang "subtitle"}}</p>
<dl>
<dt>{{t .Lang "club"}}</dt><dd>{{.Club.Name}}</dd>
<dt>{{t .Lang "person"}}</dt><dd>{{.Person}}</dd>
<dt>{{t .Lang "date"}}</dt><dd>{{date .Lang .Created}}</dd>
</dl>
<p>{{t .Lang "intro"}}</p>

<h2>{{t .Lang "overview"}}</h2>
<table>
<thead><tr><th scope="col">{{t .Lang "part"}}</th><th scope="col">{{t .Lang "state"}}</th></tr></thead>
<tbody>
<tr><td>{{t .Lang "core"}}</td><td>{{t .Lang "status.ok"}}</td></tr>
{{range .Sections}}<tr><td>{{t $.Lang (printf "section.%s" .Name)}}</td><td>{{t $.Lang (printf "sstatus.%s" .Status)}}</td></tr>
{{end}}{{range .Modules}}<tr><td>{{part $.Lang .}}</td><td>{{t $.Lang (printf "status.%s" .Status)}}{{if .Error}} ({{t $.Lang "errorCode"}} <code>{{.Error}}</code>){{end}}</td></tr>
{{end}}</tbody>
</table>
{{if .NoAccount}}<p class="note">{{t .Lang "noAccount"}}</p>{{end}}

<h2>{{t .Lang "core"}}</h2>
<p>{{t .Lang "data"}}:</p>
<ul><li><code>core/person.json</code> ({{t .Lang "yourData"}})</li><li><code>core/records.json</code> ({{t .Lang "record"}})</li></ul>
<h3>{{t .Lang "processings"}}</h3>
{{template "records" (pair .Lang .Core)}}

{{range .Sections}}
<h2>{{t $.Lang (printf "section.%s" .Name)}}</h2>
<p>{{t $.Lang "state"}}: {{t $.Lang (printf "sstatus.%s" .Status)}}</p>
{{if .Counts}}<h3>{{t $.Lang "counts"}}</h3>
<dl>{{range $k, $n := .Counts}}<dt>{{label $.Lang $k}}</dt><dd>{{$n}}</dd>{{end}}</dl>{{end}}
{{if .Path}}<p>{{t $.Lang "data"}}:</p>
<ul><li><code>{{.Path}}</code> ({{t $.Lang "yourData"}})</li></ul>{{end}}
<h3>{{t $.Lang "processings"}}</h3>
{{template "records" (pair $.Lang (records (of .Name)))}}
{{if .Files}}<h3>{{t $.Lang "files"}}</h3>
<table>
<thead><tr><th scope="col">{{t $.Lang "fileName"}}</th><th scope="col">{{t $.Lang "filePath"}}</th></tr></thead>
<tbody>
{{range .Files}}<tr><td>{{.Name}}</td><td>{{if .Path}}<code>{{.Path}}</code>{{else if eq .Status "files_incomplete"}}{{t $.Lang "file.files_incomplete_core"}}{{else}}{{t $.Lang (printf "file.%s" .Status)}}{{end}}</td></tr>
{{end}}</tbody>
</table>{{end}}
{{end}}

<h2>{{t .Lang "section.email"}}</h2>
<p>{{t .Lang "noMailLog"}}</p>
<h3>{{t .Lang "processings"}}</h3>
{{template "records" (pair .Lang (records (of "email")))}}

{{range .Modules}}
<h2>{{part $.Lang .}}</h2>
<p>{{t $.Lang "state"}}: {{t $.Lang (printf "status.%s" .Status)}}{{if .Error}} ({{t $.Lang "errorCode"}} <code>{{.Error}}</code>){{end}}</p>
{{if or .ExportPath .RecordsPath}}<p>{{t $.Lang "data"}}:</p>
<ul>{{if .ExportPath}}<li><code>{{.ExportPath}}</code> ({{t $.Lang "yourData"}})</li>{{end}}{{if .RecordsPath}}<li><code>{{.RecordsPath}}</code> ({{t $.Lang "record"}})</li>{{end}}</ul>{{else}}<p>{{t $.Lang "noData"}}</p>{{end}}
<h3>{{t $.Lang "processings"}}</h3>
{{if .Records}}{{template "records" (pair $.Lang .Records)}}{{else}}<p class="note">{{t $.Lang "noRecords"}}</p>{{end}}
{{if .Files}}<h3>{{t $.Lang "files"}}</h3>
<table>
<thead><tr><th scope="col">{{t $.Lang "fileName"}}</th><th scope="col">{{t $.Lang "filePath"}}</th></tr></thead>
<tbody>
{{range .Files}}<tr><td>{{.Name}}</td><td>{{if .Path}}<code>{{.Path}}</code>{{else}}{{t $.Lang (printf "file.%s" .Status)}}{{end}}</td></tr>
{{end}}</tbody>
</table>{{end}}
{{end}}

<h2>{{t .Lang "rights"}}</h2>
<p>{{t .Lang "rightsText"}}</p>
<h2>{{t .Lang "contact"}}</h2>
<p>{{tv .Lang "contactText" "club" .Club.Name}}</p>
{{if .Club.Contact}}<p>{{tv .Lang "contactAddress" "address" .Club.Contact}}</p>{{end}}
</body>
</html>
{{define "records"}}{{$lang := .Lang}}{{$v2 := .V2}}{{range .Doc.Records}}<div class="record">
<dl>
<dt>{{t $lang "purpose"}}</dt><dd>{{in $lang .Purpose}}</dd>
<dt>{{t $lang "categories"}}</dt><dd>{{in $lang .DataCategories}}</dd>
<dt>{{t $lang "legalBasis"}}</dt><dd>{{in $lang .LegalBasis}}</dd>
<dt>{{t $lang "retention"}}</dt><dd>{{in $lang .Retention}}</dd>
<dt>{{t $lang "recipients"}}</dt><dd>{{in $lang .Recipients}}</dd>
{{- if $v2}}
<dt>{{t $lang "recipientCats"}}</dt><dd>{{range $i, $c := .RecipientCategories}}{{if $i}}, {{end}}{{enum $lang "cat." $c}}{{else}}{{t $lang "nothing"}}{{end}}</dd>
<dt>{{t $lang "transfers"}}</dt><dd>{{range .ThirdCountryTransfers}}<dl class="transfer">
<dt>{{t $lang "country"}}</dt><dd>{{.Country}}</dd>
<dt>{{t $lang "recipient"}}</dt><dd>{{in $lang .Recipient}}</dd>
<dt>{{t $lang "safeguard"}}</dt><dd>{{enum $lang "sg." .Safeguard}}</dd>
<dt>{{t $lang "details"}}</dt><dd>{{in $lang .Details}}</dd>
</dl>{{else}}{{t $lang "nothing"}}{{end}}</dd>
{{- end}}
</dl>
</div>
{{end}}{{end}}`))

// partName is the name of the module in lang with its ID, for the part
// about the member followed by what it is.
func partName(lang string, mp modulePart) string {
	n := moduleName(lang, mp.Module)
	if mp.Kind == modcall.SubjectMember {
		n += " – " + i18n.T(lang, textPrefix+"memberPart", nil)
	}
	return n
}

// moduleName is the name of the module in lang with its ID.
func moduleName(lang string, m Module) string {
	n := m.Name[lang]
	if n == "" {
		n = m.Name["en"]
	}
	if n == "" || n == m.ID {
		return m.ID
	}
	return n + " (" + m.ID + ")"
}

type recordsCtx struct {
	Lang string
	Doc  *records.Doc
	// V2 shows the rows of vos-records.v2.
	V2 bool
}

// enumText is the text of value under prefix in lang, the value itself if
// there is none (a value of a module the texts do not know).
func enumText(lang, prefix, value string) string {
	if s, ok := i18n.Lookup(lang, textPrefix+prefix+value); ok {
		return s
	}
	return value
}

// textPrefix is the namespace of the report in the locale files of
// core/internal/i18n.
const textPrefix = "dataexport."

// textWith is the text of key in lang with the placeholders given as pairs
// of name and value.
func textWith(lang, key string, pairs ...string) (string, error) {
	if len(pairs)%2 != 0 {
		return "", fmt.Errorf("dataexport: %s: odd number of placeholder arguments", key)
	}
	vars := make(map[string]string, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		vars[pairs[i]] = pairs[i+1]
	}
	return i18n.T(lang, textPrefix+key, vars), nil
}

func renderReport(w io.Writer, lang string, d reportData) error {
	data := struct {
		reportData
		Lang string
	}{d, lang}
	if err := reportTemplate.Execute(w, data); err != nil {
		return fmt.Errorf("dataexport: report: %w", err)
	}
	return nil
}
