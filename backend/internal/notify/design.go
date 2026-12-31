package notify

import (
	"bytes"
	"encoding/json"
	"html/template"
	"strings"
)

// Email is the CONTENT of an email. The design is added when it is sent, so there is
// one place to change how every email looks.
type Email struct {
	Label   string      `json:"label,omitempty"` // small tag above the headline, e.g. "Approved"
	Warn    bool        `json:"warn,omitempty"`  // orange tag instead of aqua
	Heading string      `json:"heading"`
	Intro   string      `json:"intro"`           // a blank line starts a new paragraph
	Facts   [][2]string `json:"facts,omitempty"` // label and value
	Note    string      `json:"note,omitempty"`  // a message from the team
	Button  string      `json:"button,omitempty"`
	Link    string      `json:"link,omitempty"`
	After   string      `json:"after,omitempty"` // small print
}

// Encode turns the content into the text we keep in the queue.
func (e Email) Encode() string {
	b, _ := json.Marshal(e) // plain strings can't fail to marshal
	return string(b)
}

// decodeEmail reads it back. Plain text is fine too: it becomes a simple email.
func decodeEmail(subject, body string) Email {
	var e Email
	if json.Unmarshal([]byte(body), &e) == nil && e.Heading != "" {
		return e
	}
	return Email{Heading: subject, Intro: body}
}

// text is the version for mail apps that don't show designs.
func (e Email) text() string {
	parts := []string{e.Heading, e.Intro}
	if len(e.Facts) > 0 {
		var lines []string
		for _, f := range e.Facts {
			lines = append(lines, f[0]+": "+f[1])
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	if e.Note != "" {
		parts = append(parts, "Message from the BillEvents team:\n"+e.Note)
	}
	if e.Link != "" {
		parts = append(parts, e.Button+": "+e.Link)
	}
	if e.After != "" {
		parts = append(parts, e.After)
	}
	return strings.Join(append(parts, "BillEvents"), "\n\n")
}

// html fills in the design. html/template escapes every value, so an event called
// "<script>" is shown as text and never runs.
func (e Email) html() (string, error) {
	var b bytes.Buffer
	err := design.Execute(&b, e)
	return b.String(), err
}

// Mail apps ignore modern CSS, so this is built from tables with inline styles.
var design = template.Must(template.New("email").Funcs(template.FuncMap{
	"split": func(sep, s string) []string { return strings.Split(s, sep) },
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light">
<title>{{.Heading}}</title>
</head>
<body style="margin:0;padding:0;background:#EAF6FA;font-family:'Helvetica Neue',Helvetica,Arial,sans-serif;color:#21335E;">
<div style="display:none;max-height:0;overflow:hidden;">{{.Intro}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" bgcolor="#EAF6FA">
<tr><td align="center" style="padding:32px 14px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;">

<tr><td bgcolor="#21335E" style="background:#21335E;border-radius:20px 20px 0 0;padding:26px 36px;font-size:24px;font-weight:bold;letter-spacing:-0.5px;color:#ffffff;">bill<span style="color:#6BD6DA;">events</span></td></tr>
<tr><td bgcolor="#6BD6DA" style="background:#6BD6DA;height:5px;line-height:5px;font-size:0;">&nbsp;</td></tr>

<tr><td bgcolor="#ffffff" style="background:#ffffff;border-radius:0 0 20px 20px;padding:36px;">
{{if .Label}}<span style="display:inline-block;border-radius:99px;padding:6px 14px;font-size:12px;font-weight:bold;{{if .Warn}}background:#FFEDD5;color:#7C2D12;{{else}}background:#6BD6DA;color:#21335E;{{end}}">{{.Label}}</span>{{end}}
<h1 style="margin:{{if .Label}}18px{{else}}0{{end}} 0 0;font-size:27px;line-height:1.25;color:#21335E;">{{.Heading}}</h1>
{{range split "\n\n" .Intro}}<p style="margin:14px 0 0;font-size:16px;line-height:1.6;color:#595959;">{{.}}</p>
{{end}}
{{if .Facts}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" bgcolor="#EAF6FA" style="margin-top:26px;background:#EAF6FA;border-radius:16px;">
<tr><td style="padding:10px 22px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0">
{{range $i, $f := .Facts}}<tr>
<td valign="top" width="84" style="padding:12px 12px 12px 0;font-size:13px;line-height:1.5;color:#595959;{{if $i}}border-top:1px dashed #B9D9E0;{{end}}">{{index $f 0}}</td>
<td valign="top" style="padding:12px 0;font-size:15px;line-height:1.4;font-weight:bold;color:#21335E;{{if $i}}border-top:1px dashed #B9D9E0;{{end}}">{{index $f 1}}</td>
</tr>{{end}}
</table>
</td></tr></table>{{end}}
{{if .Note}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top:26px;">
<tr><td bgcolor="#FFF7ED" style="background:#FFF7ED;border-left:4px solid #F97316;padding:16px 20px;">
<p style="margin:0;font-size:13px;font-weight:bold;color:#21335E;">Message from the BillEvents team</p>
<p style="margin:6px 0 0;font-size:15px;line-height:1.6;color:#595959;">{{range $i, $l := split "\n" .Note}}{{if $i}}<br>{{end}}{{$l}}{{end}}</p>
</td></tr></table>{{end}}
{{if .Link}}<table role="presentation" cellpadding="0" cellspacing="0" style="margin-top:30px;">
<tr><td bgcolor="#6BD6DA" style="background:#6BD6DA;border-radius:99px;">
<a href="{{.Link}}" style="display:inline-block;padding:15px 32px;font-size:16px;font-weight:bold;color:#21335E;text-decoration:none;">{{.Button}}</a>
</td></tr></table>
<p style="margin:18px 0 0;font-size:12px;line-height:1.6;color:#6B7280;">Button not working? Copy this address into your browser:<br><a href="{{.Link}}" style="color:#0E7C86;word-break:break-all;">{{.Link}}</a></p>{{end}}
{{if .After}}<p style="margin:26px 0 0;padding-top:20px;border-top:1px solid #E5EEF1;font-size:13px;line-height:1.6;color:#595959;">{{.After}}</p>{{end}}
</td></tr>

<tr><td align="center" style="padding:24px 20px 0;font-size:12px;line-height:1.7;color:#595959;">BillEvents by BillPay<br>You received this because of activity on BillEvents. We never ask for your password by email.</td></tr>
</table>
</td></tr></table>
</body>
</html>`))
