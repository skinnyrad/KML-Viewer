package kml

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Feature is a simplified, editable representation of a KML Placemark/point.
type Feature struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Lat         float64           `json:"lat"`
	Lon         float64           `json:"lon"`
	Style       Style             `json:"style"`
	Extended    map[string]string `json:"extended,omitempty"`
}

type Style struct {
	Icon         string  `json:"icon"`  // icon key (pin, circle, square, diamond, star, flag, home, cross, triangle)
	Color        string  `json:"color"` // hex color like #e74c3c
	Scale        float64 `json:"scale"` // marker scale, default 1
	LabelVisible bool    `json:"labelVisible"`
}

// Document is the top-level container we expose to the frontend.
type Document struct {
	Name     string    `json:"name"`
	Features []Feature `json:"features"`
}

// --- XML structures for parsing KML ---

type kmlRoot struct {
	XMLName    xml.Name       `xml:"kml"`
	Document   kmlDocument    `xml:"Document"`
	Placemarks []kmlPlacemark `xml:"Placemark"`
	Folders    []kmlFolder    `xml:"Folder"`
}

type kmlDocument struct {
	Name       string         `xml:"name"`
	Placemarks []kmlPlacemark `xml:"Placemark"`
	Folders    []kmlFolder    `xml:"Folder"`
	Styles     []kmlStyle     `xml:"Style"`
	StyleMaps  []kmlStyleMap  `xml:"StyleMap"`
}

type kmlFolder struct {
	Name       string         `xml:"name"`
	Placemarks []kmlPlacemark `xml:"Placemark"`
	Folders    []kmlFolder    `xml:"Folder"`
}

type kmlPlacemark struct {
	Name         string       `xml:"name"`
	Description  string       `xml:"description"`
	StyleURL     string       `xml:"styleUrl"`
	Style        *kmlStyle    `xml:"Style"`
	Point        *kmlPoint    `xml:"Point"`
	ExtendedData *kmlExtended `xml:"ExtendedData"`
	// Also support MultiGeometry/Point
	MultiGeometry *kmlMultiGeometry `xml:"MultiGeometry"`
}

type kmlPoint struct {
	Coordinates string `xml:"coordinates"`
}

type kmlMultiGeometry struct {
	Points []kmlPoint `xml:"Point"`
}

type kmlStyle struct {
	ID         string         `xml:"id,attr"`
	IconStyle  *kmlIconStyle  `xml:"IconStyle"`
	LabelStyle *kmlLabelStyle `xml:"LabelStyle"`
}

type kmlIconStyle struct {
	Color string  `xml:"color"`
	Scale float64 `xml:"scale"`
	Icon  kmlIcon `xml:"Icon"`
}

type kmlLabelStyle struct {
	Scale float64 `xml:"scale"`
}

type kmlIcon struct {
	Href string `xml:"href"`
}

type kmlStyleMap struct {
	ID    string            `xml:"id,attr"`
	Pairs []kmlStyleMapPair `xml:"Pair"`
}

type kmlStyleMapPair struct {
	Key      string `xml:"key"`
	StyleURL string `xml:"styleUrl"`
}

type kmlExtended struct {
	Data []kmlData `xml:"Data"`
}

type kmlData struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value"`
}

// Parse reads KML from r and returns a simplified Document containing point features.
func Parse(r io.Reader) (*Document, error) {
	var root kmlRoot
	dec := xml.NewDecoder(r)
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("decode kml: %w", err)
	}

	// Build style index by id.
	styleIndex := map[string]Style{}
	for _, s := range root.Document.Styles {
		if s.ID != "" {
			st := styleFromKML(&s)
			styleIndex["#"+s.ID] = st
			styleIndex[s.ID] = st
		}
	}
	// Resolve style maps (use "normal" key).
	for _, sm := range root.Document.StyleMaps {
		for _, p := range sm.Pairs {
			if p.Key == "normal" {
				if st, ok := styleIndex[p.StyleURL]; ok {
					styleIndex["#"+sm.ID] = st
					styleIndex[sm.ID] = st
				} else if st, ok := styleIndex[strings.TrimPrefix(p.StyleURL, "#")]; ok {
					styleIndex["#"+sm.ID] = st
					styleIndex[sm.ID] = st
				}
			}
		}
	}

	doc := &Document{
		Name:     root.Document.Name,
		Features: []Feature{},
	}

	var walkFolder func(f kmlFolder)
	var addPlacemark func(p kmlPlacemark)
	nextID := 1

	addPlacemark = func(p kmlPlacemark) {
		coordsList := []string{}
		if p.Point != nil {
			coordsList = append(coordsList, p.Point.Coordinates)
		}
		if p.MultiGeometry != nil {
			for _, pt := range p.MultiGeometry.Points {
				coordsList = append(coordsList, pt.Coordinates)
			}
		}
		for _, cstr := range coordsList {
			lon, lat, ok := parseCoordinates(cstr)
			if !ok {
				continue
			}
			st := defaultStyle()
			// Inline style takes precedence.
			if p.Style != nil && (p.Style.IconStyle != nil || p.Style.LabelStyle != nil) {
				st = styleFromKML(p.Style)
			} else if p.StyleURL != "" {
				if s, ok := styleIndex[p.StyleURL]; ok {
					st = s
				} else if s, ok := styleIndex[strings.TrimPrefix(p.StyleURL, "#")]; ok {
					st = s
				}
			}
			ext := map[string]string{}
			if p.ExtendedData != nil {
				for _, d := range p.ExtendedData.Data {
					ext[d.Name] = d.Value
				}
			}
			f := Feature{
				ID:          fmt.Sprintf("f%d", nextID),
				Name:        strings.TrimSpace(p.Name),
				Description: strings.TrimSpace(p.Description),
				Lat:         lat,
				Lon:         lon,
				Style:       st,
				Extended:    ext,
			}
			nextID++
			doc.Features = append(doc.Features, f)
		}
	}

	walkFolder = func(f kmlFolder) {
		for _, p := range f.Placemarks {
			addPlacemark(p)
		}
		for _, sub := range f.Folders {
			walkFolder(sub)
		}
	}

	for _, p := range root.Document.Placemarks {
		addPlacemark(p)
	}
	for _, f := range root.Document.Folders {
		walkFolder(f)
	}
	for _, p := range root.Placemarks {
		addPlacemark(p)
	}
	for _, f := range root.Folders {
		walkFolder(f)
	}

	if doc.Name == "" {
		doc.Name = "Untitled"
	}
	return doc, nil
}

func parseCoordinates(s string) (lon, lat float64, ok bool) {
	s = strings.TrimSpace(s)
	// coordinates can be "lon,lat[,alt]" possibly with whitespace/newlines
	// take first token
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\t' || r == '\r'
	})
	if len(fields) == 0 {
		return 0, 0, false
	}
	parts := strings.Split(strings.TrimSpace(fields[0]), ",")
	if len(parts) < 2 {
		return 0, 0, false
	}
	lon, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lat, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return lon, lat, true
}

func defaultStyle() Style {
	return Style{
		Icon:         "pin",
		Color:        "#3388ff",
		Scale:        1.0,
		LabelVisible: false,
	}
}

func styleFromKML(s *kmlStyle) Style {
	st := defaultStyle()
	if s == nil {
		return st
	}
	if s.LabelStyle != nil && s.LabelStyle.Scale > 0 {
		st.LabelVisible = true
	}
	is := s.IconStyle
	if is == nil {
		return st
	}
	if is.Scale > 0 {
		st.Scale = is.Scale
	}
	if is.Color != "" {
		st.Color = kmlColorToHex(is.Color)
	}
	if is.Icon.Href != "" {
		st.Icon = iconFromHref(is.Icon.Href)
		// Try to infer color from standard google icon URLs
		if c := colorFromHref(is.Icon.Href); c != "" && is.Color == "" {
			st.Color = c
		}
	}
	return st
}

// kmlColorToHex converts KML aabbggrr to #rrggbb.
func kmlColorToHex(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	if len(s) == 8 {
		// aabbggrr
		bb := s[2:4]
		gg := s[4:6]
		rr := s[6:8]
		return "#" + strings.ToLower(rr+gg+bb)
	}
	if len(s) == 6 {
		return "#" + strings.ToLower(s)
	}
	return "#3388ff"
}

func iconFromHref(href string) string {
	h := strings.ToLower(href)
	switch {
	case strings.Contains(h, "pushpin") || strings.Contains(h, "ylw-pushpin") || strings.Contains(h, "red-pushpin"):
		return "pin"
	case strings.Contains(h, "paddle"):
		return "pin"
	case strings.Contains(h, "circle"):
		return "circle"
	case strings.Contains(h, "square") || strings.Contains(h, "polygon"):
		return "square"
	case strings.Contains(h, "diamond"):
		return "diamond"
	case strings.Contains(h, "star"):
		return "star"
	case strings.Contains(h, "flag"):
		return "flag"
	case strings.Contains(h, "home") || strings.Contains(h, "lodging"):
		return "home"
	case strings.Contains(h, "cross") || strings.Contains(h, "hospital") || strings.Contains(h, "medical"):
		return "cross"
	case strings.Contains(h, "triangle"):
		return "triangle"
	case strings.Contains(h, "arrow"):
		return "triangle"
	default:
		return "pin"
	}
}

func colorFromHref(href string) string {
	h := strings.ToLower(href)
	colors := map[string]string{
		"red":    "#e74c3c",
		"blue":   "#3388ff",
		"grn":    "#2ecc71",
		"green":  "#2ecc71",
		"ylw":    "#f1c40f",
		"yellow": "#f1c40f",
		"purple": "#9b59b6",
		"pink":   "#e91e8a",
		"orange": "#e67e22",
		"ltblu":  "#5dade2",
		"wht":    "#ecf0f1",
		"white":  "#ecf0f1",
	}
	for k, v := range colors {
		if strings.Contains(h, k) {
			return v
		}
	}
	return ""
}

// Write writes a Document as a KML file.
func Write(w io.Writer, doc *Document) error {
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")

	start := xml.StartElement{
		Name: xml.Name{Local: "kml"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: "http://www.opengis.net/kml/2.2"}},
	}
	if err := enc.EncodeToken(start); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "Document"}}); err != nil {
		return err
	}
	if err := encodeElement(enc, "name", doc.Name); err != nil {
		return err
	}

	// Define one style per feature for fidelity.
	for _, f := range doc.Features {
		sid := "style-" + sanitizeID(f.ID)
		if err := writeStyle(enc, sid, f.Style); err != nil {
			return err
		}
	}

	for _, f := range doc.Features {
		if err := writePlacemark(enc, f); err != nil {
			return err
		}
	}

	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "Document"}}); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "kml"}}); err != nil {
		return err
	}
	if err := enc.Flush(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func writeStyle(enc *xml.Encoder, id string, st Style) error {
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "Style"}, Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: id}}}); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "IconStyle"}}); err != nil {
		return err
	}
	if err := encodeElement(enc, "color", hexToKMLColor(st.Color)); err != nil {
		return err
	}
	scale := st.Scale
	if scale <= 0 {
		scale = 1.0
	}
	if err := encodeElement(enc, "scale", fmt.Sprintf("%.2f", scale)); err != nil {
		return err
	}
	// Icon href: use a generic pushpin colored via KML color; keep href simple.
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "Icon"}}); err != nil {
		return err
	}
	if err := encodeElement(enc, "href", hrefForIcon(st.Icon)); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "Icon"}}); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "IconStyle"}}); err != nil {
		return err
	}
	// LabelStyle scale 0 hides labels, >0 shows them.
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "LabelStyle"}}); err != nil {
		return err
	}
	labelScale := "0"
	if st.LabelVisible {
		labelScale = "1"
	}
	if err := encodeElement(enc, "scale", labelScale); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "LabelStyle"}}); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "Style"}}); err != nil {
		return err
	}
	return nil
}

func writePlacemark(enc *xml.Encoder, f Feature) error {
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "Placemark"}}); err != nil {
		return err
	}
	if err := encodeElement(enc, "name", f.Name); err != nil {
		return err
	}
	if f.Description != "" {
		if err := encodeElement(enc, "description", f.Description); err != nil {
			return err
		}
	}
	if err := encodeElement(enc, "styleUrl", "#style-"+sanitizeID(f.ID)); err != nil {
		return err
	}
	if len(f.Extended) > 0 {
		if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "ExtendedData"}}); err != nil {
			return err
		}
		keys := make([]string, 0, len(f.Extended))
		for k := range f.Extended {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := f.Extended[k]
			se := xml.StartElement{Name: xml.Name{Local: "Data"}, Attr: []xml.Attr{{Name: xml.Name{Local: "name"}, Value: k}}}
			if err := enc.EncodeToken(se); err != nil {
				return err
			}
			if err := encodeElement(enc, "value", v); err != nil {
				return err
			}
			if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "Data"}}); err != nil {
				return err
			}
		}
		if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "ExtendedData"}}); err != nil {
			return err
		}
	}
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "Point"}}); err != nil {
		return err
	}
	if err := encodeElement(enc, "coordinates", fmt.Sprintf("%.8f,%.8f,0", f.Lon, f.Lat)); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "Point"}}); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "Placemark"}}); err != nil {
		return err
	}
	return nil
}

func encodeElement(enc *xml.Encoder, name, value string) error {
	if err := enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: name}}); err != nil {
		return err
	}
	if err := enc.EncodeToken(xml.CharData([]byte(value))); err != nil {
		return err
	}
	return enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: name}})
}

func hexToKMLColor(hex string) string {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return "ff5788ff" // default blue, aabbggrr
	}
	rr := hex[0:2]
	gg := hex[2:4]
	bb := hex[4:6]
	return "ff" + strings.ToLower(bb+gg+rr)
}

func hrefForIcon(icon string) string {
	// Use Google-style pushpin URLs so other KML viewers recognize them; color comes from IconStyle color.
	switch icon {
	case "circle":
		return "http://maps.google.com/mapfiles/kml/shapes/placemark_circle.png"
	case "square":
		return "http://maps.google.com/mapfiles/kml/shapes/placemark_square.png"
	case "star":
		return "http://maps.google.com/mapfiles/kml/paddle/ylw-stars.png"
	case "flag":
		return "http://maps.google.com/mapfiles/kml/shapes/flag.png"
	case "home":
		return "http://maps.google.com/mapfiles/kml/shapes/homegardenbusiness.png"
	case "cross":
		return "http://maps.google.com/mapfiles/kml/shapes/cross-hairs.png"
	case "triangle":
		return "http://maps.google.com/mapfiles/kml/shapes/triangle.png"
	case "diamond":
		return "http://maps.google.com/mapfiles/kml/shapes/diamond.png"
	default:
		return "http://maps.google.com/mapfiles/kml/pushpin/ylw-pushpin.png"
	}
}

func sanitizeID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "id"
	}
	return b.String()
}
