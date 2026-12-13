package scene

import "testing"

// Twelve lines kept out of the legend one by one share their style's
// entry, drawn like them.
func TestLegendStyleEntry(t *testing.T) {
	s := New("cp")
	s.Styles["rail"] = Style{Legend: "CP lines"}
	for _, id := range []string{"a", "b", "c"} {
		s.Lines = append(s.Lines, &Line{ID: id, Label: id, Unlisted: true, Mode: "rail", Style: Style{Stroke: "#007A33", StrokeWidth: 3}})
		s.Edges = append(s.Edges, &Edge{ID: id + ".1", From: id + "1", To: id + "2", Line: id})
	}
	es := s.LegendEntries()
	if len(es) != 1 || es[0].Text != "CP lines" || es[0].Style.Stroke != "#007A33" || es[0].Style.StrokeWidth != 3 {
		t.Fatalf("entries %+v, want one CP lines entry in green", es)
	}
	// A line not drawn does not bring the style in.
	s.Edges = nil
	if es := s.LegendEntries(); len(es) != 0 {
		t.Errorf("no line drawn: entries %+v", es)
	}
}

// Lines drawn alike (same colour, width, dash, casing) share one legend
// entry that names them all.
func TestLegendMergesLinesDrawnAlike(t *testing.T) {
	s := New("tram")
	for _, l := range []struct{ id, name, col string }{{"1", "Tram 1", "#00985F"}, {"2", "Tram 2", "#00985F"}, {"3", "Tram 3", "#E2001A"}} {
		s.Lines = append(s.Lines, &Line{ID: l.id, Label: l.name, Style: Style{Stroke: l.col, StrokeWidth: 3}})
		s.Edges = append(s.Edges, &Edge{ID: l.id + ".1", From: "a" + l.id, To: "b" + l.id, Line: l.id})
	}
	es := s.LegendEntries()
	if len(es) != 2 || es[0].Text != "Tram 1, 2" || len(es[0].Lines) != 2 || es[1].Text != "Tram 3" {
		t.Errorf("entries %+v", es)
	}
	if got := JoinNames([]string{"Red", "Blue"}); got != "Red, Blue" {
		t.Error(got)
	}
	if c, ok := Hex("teal"); !ok || c != "#008080" {
		t.Errorf("teal: %s %v", c, ok)
	}
}
