package evenhub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The plugin's widget layout (evenhub/public/widget/layout.json, stage 21.2) must have the geometry this package cuts
// its lines for: a line cut to a width that the container is not is a line the glasses wrap or clip.
func TestWidgetLayoutMatchesTheGeometry(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "evenhub", "public", "widget", "layout.json"))
	if os.IsNotExist(err) {
		t.Skip("the plugin's package is not in this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	type text struct {
		Name   string `json:"containerName"`
		X      int    `json:"xPosition"`
		Y      int    `json:"yPosition"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	var layout map[string]struct {
		Texts []text `json:"textObject"`
	}
	if err := json.Unmarshal(raw, &layout); err != nil {
		t.Fatal(err)
	}
	want := map[string][]text{
		"card": {
			{"card_head", CardX, 16, CardWidth, HeadHeight},
			{"card_body", CardX, 16 + HeadHeight, CardWidth, BodyHeight},
		},
		"expanded": {
			{"exp_head", ExpandedX, 16, ExpandedWidth, HeadHeight},
			{"exp_body", ExpandedX, 16 + HeadHeight, ExpandedWidth, BodyHeight},
		},
	}
	for view, boxes := range want {
		got := layout[view].Texts
		if len(got) != len(boxes) {
			t.Fatalf("%s: %d text containers, want %d", view, len(got), len(boxes))
		}
		for i, w := range boxes {
			if got[i] != w {
				t.Errorf("%s[%d] = %+v, want %+v", view, i, got[i], w)
			}
		}
	}
}
