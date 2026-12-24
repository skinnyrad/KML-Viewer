package kml

import (
	"bytes"
	"strings"
	"testing"
)

const sampleKML = `<?xml version="1.0" encoding="UTF-8"?>
<kml xmlns="http://www.opengis.net/kml/2.2">
  <Document>
    <name>Trip</name>
    <Style id="red">
      <IconStyle>
        <color>ff0000ff</color>
        <scale>1.4</scale>
        <Icon><href>http://maps.google.com/mapfiles/kml/pushpin/red-pushpin.png</href></Icon>
      </IconStyle>
    </Style>
    <StyleMap id="redMap">
      <Pair><key>normal</key><styleUrl>#red</styleUrl></Pair>
    </StyleMap>
    <Folder>
      <name>Waypoints</name>
      <Placemark>
        <name>Start</name>
        <description>Beginning</description>
        <styleUrl>#redMap</styleUrl>
        <Point><coordinates>-122.4194,37.7749,0</coordinates></Point>
        <ExtendedData><Data name="note"><value>hello</value></Data></ExtendedData>
      </Placemark>
      <Placemark>
        <name>End</name>
        <Style><IconStyle><color>ff55aa33</color><Icon><href>http://maps.google.com/mapfiles/kml/shapes/star.png</href></Icon></IconStyle></Style>
        <Point><coordinates>-121.5,38.5</coordinates></Point>
      </Placemark>
    </Folder>
  </Document>
</kml>`

func TestParseAndWriteRoundTrip(t *testing.T) {
	doc, err := Parse(strings.NewReader(sampleKML))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if doc.Name != "Trip" {
		t.Fatalf("name = %q", doc.Name)
	}
	if len(doc.Features) != 2 {
		t.Fatalf("got %d features, want 2", len(doc.Features))
	}
	first := doc.Features[0]
	if first.Name != "Start" || first.Lat != 37.7749 || first.Lon != -122.4194 {
		t.Fatalf("unexpected first feature: %+v", first)
	}
	// ff0000ff -> #ff0000 (red)
	if first.Style.Color != "#ff0000" {
		t.Fatalf("color = %q, want #ff0000", first.Style.Color)
	}
	if first.Style.Scale != 1.4 {
		t.Fatalf("scale = %v", first.Style.Scale)
	}
	if first.Extended["note"] != "hello" {
		t.Fatalf("extended = %v", first.Extended)
	}
	if doc.Features[1].Style.Icon != "star" {
		t.Fatalf("icon = %q, want star", doc.Features[1].Style.Icon)
	}

	var buf bytes.Buffer
	if err := Write(&buf, doc); err != nil {
		t.Fatalf("write: %v", err)
	}
	doc2, err := Parse(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("reparse: %v\n%s", err, buf.String())
	}
	if len(doc2.Features) != 2 || doc2.Features[0].Name != "Start" || doc2.Features[0].Lat != first.Lat || doc2.Features[0].Lon != first.Lon {
		t.Fatalf("roundtrip mismatch: %+v", doc2.Features)
	}
	if doc2.Features[0].Style.Color != first.Style.Color {
		t.Fatalf("roundtrip color mismatch: %q vs %q", doc2.Features[0].Style.Color, first.Style.Color)
	}
}

func TestParseMultiGeometryAndNoDocumentName(t *testing.T) {
	in := `<kml><Document><Placemark><name>Multi</name><MultiGeometry><Point><coordinates>10,20</coordinates></Point><Point><coordinates>11,21</coordinates></Point></MultiGeometry></Placemark></Document></kml>`
	doc, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Features) != 2 || doc.Features[0].Lon != 10 || doc.Features[1].Lat != 21 {
		t.Fatalf("unexpected features: %+v", doc.Features)
	}
}
