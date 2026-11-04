package dataexport

import (
	"fmt"
	"html/template"
	"io"
	"time"
)

// reportData is what bericht.html and report.html show.
type reportData struct {
	Club      Club
	Person    string
	Created   time.Time
	NoAccount bool
	Core      *recordsDoc
	Modules   []modulePart
}

// texts holds every text of the report, German and English.
var texts = map[string]map[string]string{
	"de": {
		"title":                   "Auskunft über Ihre gespeicherten Daten",
		"subtitle":                "Auskunft nach Art. 15 DSGVO",
		"club":                    "Verein",
		"date":                    "Erstellt am",
		"person":                  "Person",
		"intro":                   "Diese Auskunft enthält alle Daten, die der Kern von VereinOS und die installierten Module über Sie gespeichert haben. Die Daten selbst liegen als Dateien in derselben ZIP-Datei; diese Seite erklärt, wozu sie dienen und wie lange sie bleiben.",
		"overview":                "Übersicht",
		"part":                    "Teil",
		"state":                   "Status",
		"core":                    "Kern (Konto, Mitgliedschaft, Prüfprotokoll)",
		"noAccount":               "Kein Konto – Module kennen diese Person nicht. Es wurde deshalb kein Modul gefragt.",
		"processings":             "Verarbeitungen",
		"purpose":                 "Zweck",
		"categories":              "Datenarten",
		"legalBasis":              "Rechtsgrundlage",
		"retention":               "Frist",
		"recipients":              "Empfänger",
		"noRecords":               "Zwecke/Fristen nicht verfügbar: Das Modul hat sein Verarbeitungsverzeichnis nicht geliefert.",
		"files":                   "Dateien",
		"fileName":                "Name",
		"filePath":                "In der ZIP-Datei",
		"data":                    "Daten in der ZIP-Datei",
		"yourData":                "Ihre Daten",
		"record":                  "Verarbeitungsverzeichnis",
		"noData":                  "Keine Daten aus diesem Modul in der ZIP-Datei.",
		"rights":                  "Ihre Rechte",
		"rightsText":              "Sie haben das Recht auf Berichtigung (Art. 16 DSGVO), Löschung (Art. 17), Einschränkung der Verarbeitung (Art. 18), Datenübertragbarkeit (Art. 20) und Widerspruch (Art. 21). Außerdem können Sie sich bei einer Datenschutz-Aufsichtsbehörde beschweren (Art. 77).",
		"contact":                 "Kontakt",
		"contactText":             "Wenden Sie sich mit Fragen und Anträgen an den Vorstand des Vereins %s.",
		"contactAddress":          "Adresse für Ihre Anfrage: %s",
		"status.ok":               "vollständig",
		"status.error":            "Fehler im Modul",
		"status.invalid":          "ungültige Antwort (Vertrag verletzt)",
		"status.too_large":        "zu groß",
		"status.unreachable":      "nicht erreichbar",
		"status.files_incomplete": "Dateien unvollständig",
		"errorCode":               "Fehlercode",
		"file.too_large":          "zu groß, nicht enthalten",
		"file.files_incomplete":   "nicht enthalten (Größe oder Prüfsumme stimmte nicht)",
	},
	"en": {
		"title":                   "Information about your stored data",
		"subtitle":                "Access under Art. 15 GDPR",
		"club":                    "Club",
		"date":                    "Created on",
		"person":                  "Person",
		"intro":                   "This report holds all data the core of VereinOS and the installed modules have stored about you. The data itself lies as files in the same ZIP file; this page explains what it is for and how long it is kept.",
		"overview":                "Overview",
		"part":                    "Part",
		"state":                   "Status",
		"core":                    "Core (account, membership, audit log)",
		"noAccount":               "No account – modules do not know this person. No module was asked.",
		"processings":             "Processing activities",
		"purpose":                 "Purpose",
		"categories":              "Categories of data",
		"legalBasis":              "Legal basis",
		"retention":               "Retention",
		"recipients":              "Recipients",
		"noRecords":               "Purposes/retention not available: the module did not deliver its record of processing activities.",
		"files":                   "Files",
		"fileName":                "Name",
		"filePath":                "In the ZIP file",
		"data":                    "Data in the ZIP file",
		"yourData":                "your data",
		"record":                  "record of processing activities",
		"noData":                  "No data from this module in the ZIP file.",
		"rights":                  "Your rights",
		"rightsText":              "You have the right to rectification (Art. 16 GDPR), erasure (Art. 17), restriction of processing (Art. 18), data portability (Art. 20) and to object (Art. 21). You can also lodge a complaint with a data protection supervisory authority (Art. 77).",
		"contact":                 "Contact",
		"contactText":             "Please send questions and requests to the board of the club %s.",
		"contactAddress":          "Address for your request: %s",
		"status.ok":               "complete",
		"status.error":            "error in the module",
		"status.invalid":          "invalid answer (contract violated)",
		"status.too_large":        "too large",
		"status.unreachable":      "not reachable",
		"status.files_incomplete": "files incomplete",
		"errorCode":               "error code",
		"file.too_large":          "too large, not included",
		"file.files_incomplete":   "not included (size or checksum did not match)",
	},
}

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"t":    func(lang, key string) string { return texts[lang][key] },
	"tf":   func(lang, key string, a ...any) string { return fmt.Sprintf(texts[lang][key], a...) },
	"in":   func(lang string, t text) string { return t.In(lang) },
	"name": moduleName,
	"pair": func(lang string, d *recordsDoc) recordsCtx { return recordsCtx{Lang: lang, Doc: d} },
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
{{range .Modules}}<tr><td>{{name $.Lang .Module}}</td><td>{{t $.Lang (printf "status.%s" .Status)}}{{if .Error}} ({{t $.Lang "errorCode"}} <code>{{.Error}}</code>){{end}}</td></tr>
{{end}}</tbody>
</table>
{{if .NoAccount}}<p class="note">{{t .Lang "noAccount"}}</p>{{end}}

<h2>{{t .Lang "core"}}</h2>
<p>{{t .Lang "data"}}:</p>
<ul><li><code>core/person.json</code> ({{t .Lang "yourData"}})</li><li><code>core/records.json</code> ({{t .Lang "record"}})</li></ul>
<h3>{{t .Lang "processings"}}</h3>
{{template "records" (pair .Lang .Core)}}

{{range .Modules}}
<h2>{{name $.Lang .Module}}</h2>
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
<p>{{tf .Lang "contactText" .Club.Name}}</p>
{{if .Club.Contact}}<p>{{tf .Lang "contactAddress" .Club.Contact}}</p>{{end}}
</body>
</html>
{{define "records"}}{{$lang := .Lang}}{{range .Doc.Records}}<div class="record">
<dl>
<dt>{{t $lang "purpose"}}</dt><dd>{{in $lang .Purpose}}</dd>
<dt>{{t $lang "categories"}}</dt><dd>{{in $lang .DataCategories}}</dd>
<dt>{{t $lang "legalBasis"}}</dt><dd>{{in $lang .LegalBasis}}</dd>
<dt>{{t $lang "retention"}}</dt><dd>{{in $lang .Retention}}</dd>
<dt>{{t $lang "recipients"}}</dt><dd>{{in $lang .Recipients}}</dd>
</dl>
</div>
{{end}}{{end}}`))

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
	Doc  *recordsDoc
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
