package infrastructure

import (
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"strings"
)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
`

type plistEntry struct {
	key   string
	value any
}

type plistDict []plistEntry

type plistData []byte

func (d plistDict) writeTo(out *strings.Builder) {
	out.WriteString("<dict>\n")
	for _, entry := range d {
		out.WriteString("<key>" + escapeXML(entry.key) + "</key>\n")
		writeValue(out, entry.value)
	}
	out.WriteString("</dict>\n")
}

func writeValue(out *strings.Builder, value any) {
	switch v := value.(type) {
	case string:
		out.WriteString("<string>" + escapeXML(v) + "</string>\n")
	case int:
		out.WriteString(fmt.Sprintf("<integer>%d</integer>\n", v))
	case plistData:
		out.WriteString("<data>" + base64.StdEncoding.EncodeToString(v) + "</data>\n")
	case []plistDict:
		out.WriteString("<array>\n")
		for _, item := range v {
			item.writeTo(out)
		}
		out.WriteString("</array>\n")
	}
}

func escapeXML(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
