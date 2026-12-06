package evenhub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The plugin's widget layout (evenhub/public/widget/layout.json) must have the geometry this package cuts its lines
// and draws its pictures for: a line cut to a width that the container is not is a line the glasses wrap or clip, and
// a picture of another size is scaled and cropped.
func TestWidgetLayoutMatchesTheGeometry(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "evenhub", "public", "widget", "layout.json"))
	if os.IsNotExist(err) {
		t.Skip("the plugin's package is not in this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	type box struct {
		Name   string `json:"containerName"`
		X      int    `json:"xPosition"`
		Y      int    `json:"yPosition"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	var layout map[string]struct {
		Texts  []box `json:"textObject"`
		Images []box `json:"imageObject"`
	}
	if err := json.Unmarshal(raw, &layout); err != nil {
		t.Fatal(err)
	}
	table := BodyLines * LineHeight
	want := map[string][]box{
		"card": {
			{"sum", CardSumX, 16, CardSumW, LineHeight},
			{"rule", CardX, 50, CardWidth, 2},
			{"t1", CardX, CardItemY, CardWidth, LineHeight},
			{"m1", CardX, CardItemY + LineHeight, CardWidth, LineHeight},
			{"t2", CardX, CardItemY + CardItemGap, CardWidth, LineHeight},
			{"m2", CardX, CardItemY + CardItemGap + LineHeight, CardWidth, LineHeight},
			{"t3", CardX, CardItemY + 2*CardItemGap, CardWidth, LineHeight},
			{"m3", CardX, CardItemY + 2*CardItemGap + LineHeight, CardWidth, LineHeight},
			{"icon", CardX, 16, IconSize, IconSize},
			{"week", CardWeekX, 16, WeekW, WeekH},
		},
		"expanded": {
			{"exp_sum", ExpSumX, 16, ExpSumW, LineHeight},
			{"rule", ExpandedX, 50, ExpandedWidth, 2},
			{"when", ExpandedX, RowY, WhenW, table},
			{"course", ExpCourseX, RowY, ExpCourseW, table},
			{"titles", ExpTitleX, RowY, ExpTitleW, table},
			{"icon", ExpandedX, 16, IconSize, IconSize},
			{"week", ExpWeekX, 16, WeekW, WeekH},
		},
	}
	for view, boxes := range want {
		got := append(append([]box{}, layout[view].Texts...), layout[view].Images...)
		if len(got) != len(boxes) {
			t.Fatalf("%s: %d containers, want %d", view, len(got), len(boxes))
		}
		for i, w := range boxes {
			if got[i] != w {
				t.Errorf("%s[%d] = %+v, want %+v", view, i, got[i], w)
			}
		}
	}
}

// The widget's default pictures (shown while the first answer loads) must be valid, or the Even app refuses the widget.
func TestWidgetDefaultPictures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "evenhub", "templates", "widget-manifest.template.json"))
	if os.IsNotExist(err) {
		t.Skip("the plugin's package is not in this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		DefaultData struct {
			Response map[string]string `json:"response"`
		} `json:"defaultData"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if w, h, _ := decodePNG(t, manifest.DefaultData.Response["icon"]); w != IconSize || h != IconSize {
		t.Errorf("icon %dx%d", w, h)
	}
	// the icon shown before the first answer is the one the server draws, so the widget does not change its look
	if manifest.DefaultData.Response["icon"] != CalendarIcon() {
		t.Error("the default icon is not CalendarIcon(): put the server's picture into the template")
	}
	if w, h, _ := decodePNG(t, manifest.DefaultData.Response["week"]); w != WeekW || h != WeekH {
		t.Errorf("week %dx%d", w, h)
	}
}
