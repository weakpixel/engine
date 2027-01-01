package testreport

import (
	"errors"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	const good = `{"event":"start","test":"TestA"}` + "\n\n" + `{"event":"fail","test":"TestA","problems":[{"key":"a.gs","line":2,"col":3,"message":"no"}]}` + "\n"
	tests := []struct {
		name, in string
		events   int
		err      string
	}{
		{"complete", good + `{"event":"end","failed":1}` + "\nmore", 3, ""},
		{"broke off", good, 2, ErrNoEnd.Error()},
		{"empty", "", 0, ErrNoEnd.Error()},
		{"other text", "flag provided but not defined: -test\n", 0, "not an event"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []Event
			err := Read(strings.NewReader(tt.in), func(e Event) { got = append(got, e) })
			if len(got) != tt.events || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("%d events, error %v", len(got), err)
			}
			if len(got) > 1 && got[1].Problems[0].String() != "a.gs:2:3: no" {
				t.Errorf("problem = %s", got[1].Problems[0])
			}
		})
	}
	if err := Read(strings.NewReader(""), nil); !errors.Is(err, ErrNoEnd) {
		t.Errorf("err = %v", err)
	}
}
