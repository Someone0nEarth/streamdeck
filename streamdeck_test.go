package streamdeck

import "testing"

func plusDevice() *Device {
	return &Device{
		Columns:           4,
		Rows:              2,
		Keys:              30,
		Knobs:             4,
		ScreenWidth:       800,
		ScreenHeight:      100,
		ScreenSegments:    4,
		keyStateOffset:    4,
		translateKeyIndex: identity,
		keyState:          make([]byte, 30),
	}
}

func drain(kch chan Key) []Key {
	var keys []Key
	for {
		select {
		case k := <-kch:
			keys = append(keys, k)
		default:
			return keys
		}
	}
}

func report(inputType uint8) []byte {
	b := make([]byte, plusInputReportSize)
	b[0] = 1
	b[INPUT_POSITION_TYPE_ID] = inputType
	return b
}

func TestPlusButtonReportKeepsKnobState(t *testing.T) {
	d := plusDevice()
	kch := make(chan Key, 16)

	// knob 0 is pressed and held
	knob := report(INPUT_TYPE_ID_KNOB)
	knob[INPUT_POSITION_KNOB_USAGE_ID] = INPUT_KNOB_USAGE_PRESS
	knob[INPUT_KNOB_STATE_OFFSET] = 1
	d.sendKnobEventsToChannel(knob, kch)
	if got := drain(kch); len(got) != 1 || got[0] != (Key{Index: 8, Pressed: true, Holdable: true}) {
		t.Fatalf("knob press: got %+v", got)
	}

	// key 2 is pressed meanwhile: must not release the knob
	button := report(INPUT_TYPE_ID_BUTTON)
	button[4+2] = 1
	d.sendButtonKeyEventsToChannel(button, kch)
	if got := drain(kch); len(got) != 1 || got[0] != (Key{Index: 2, Pressed: true, Holdable: true}) {
		t.Fatalf("key press while knob is held: got %+v", got)
	}

	// the knob is released: exactly one release event
	knob[INPUT_KNOB_STATE_OFFSET] = 0
	d.sendKnobEventsToChannel(knob, kch)
	if got := drain(kch); len(got) != 1 || got[0] != (Key{Index: 8, Pressed: false, Holdable: true}) {
		t.Fatalf("knob release: got %+v", got)
	}
}

func TestButtonReportTranslatesKeyIndex(t *testing.T) {
	d := &Device{
		Columns:           5,
		Rows:              3,
		Keys:              15,
		keyStateOffset:    1,
		translateKeyIndex: translateRightToLeft,
		keyState:          make([]byte, 15),
	}
	kch := make(chan Key, 16)

	b := make([]byte, 16)
	b[1] = 1 // first key in the report is the rightmost of the top row
	d.sendButtonKeyEventsToChannel(b, kch)
	if got := drain(kch); len(got) != 1 || got[0].Index != 4 {
		t.Fatalf("got %+v, want index 4", got)
	}
}

func TestPlusKnobTurn(t *testing.T) {
	d := plusDevice()
	kch := make(chan Key, 16)

	tests := []struct {
		knob  uint8
		value byte
		index uint8
		count int
	}{
		{0, 0x01, 16, 1}, // one tick to the right
		{0, 0xff, 12, 1}, // one tick to the left
		{3, 0x03, 19, 3}, // turned fast: one event per tick
		{3, 0xfd, 15, 3},
	}
	for _, tt := range tests {
		r := report(INPUT_TYPE_ID_KNOB)
		r[INPUT_POSITION_KNOB_USAGE_ID] = INPUT_KNOB_USAGE_DIAL
		r[INPUT_KNOB_STATE_OFFSET+tt.knob] = tt.value
		d.sendKnobEventsToChannel(r, kch)
		got := drain(kch)
		if len(got) != tt.count {
			t.Errorf("knob %d value %#x: got %d events, want %d", tt.knob, tt.value, len(got), tt.count)
		}
		for _, k := range got {
			if k != (Key{Index: tt.index, Pressed: true}) {
				t.Errorf("knob %d value %#x: got %+v, want index %d", tt.knob, tt.value, k, tt.index)
			}
		}
	}
}

func TestPlusTouch(t *testing.T) {
	d := plusDevice()
	kch := make(chan Key, 16)

	tests := []struct {
		name  string
		usage uint8
		x, x2 uint16
		index int // -1: no event
	}{
		{"short, segment 0", INPUT_TOUCH_USAGE_SHORT, 10, 0, 20},
		{"short, segment 3", INPUT_TOUCH_USAGE_SHORT, 799, 0, 23},
		{"short, right edge", INPUT_TOUCH_USAGE_SHORT, 800, 0, 23},
		{"long, segment 1", INPUT_TOUCH_USAGE_LONG, 250, 0, 25},
		{"swipe to the right", INPUT_TOUCH_USAGE_SWIPE, 100, 600, 28},
		{"swipe to the left", INPUT_TOUCH_USAGE_SWIPE, 600, 100, 29},
		{"swipe on the spot", INPUT_TOUCH_USAGE_SWIPE, 100, 110, -1},
		{"unknown kind of touch", 9, 100, 0, -1},
	}
	for _, tt := range tests {
		r := report(INPUT_TYPE_ID_TOUCH)
		r[INPUT_POSITION_TOUCH_USAGE_ID] = tt.usage
		r[INPUT_POSITION_TOUCH_X_ID] = byte(tt.x)
		r[INPUT_POSITION_TOUCH_X_ID+1] = byte(tt.x >> 8)
		r[INPUT_POSITION_TOUCH_X2_ID] = byte(tt.x2)
		r[INPUT_POSITION_TOUCH_X2_ID+1] = byte(tt.x2 >> 8)
		d.sendTouchEventsToChannel(r, kch)
		got := drain(kch)
		if tt.index < 0 {
			if len(got) != 0 {
				t.Errorf("%s: got %+v, want no event", tt.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0] != (Key{Index: uint8(tt.index), Pressed: true}) {
			t.Errorf("%s: got %+v, want index %d", tt.name, got, tt.index)
		}
	}
}
