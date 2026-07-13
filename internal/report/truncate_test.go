package report

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateEventMessageBoundaries(t *testing.T) {
	t.Parallel()

	for _, size := range []int{maxTextEventMessageRunes - 1, maxTextEventMessageRunes} {
		input := strings.Repeat("界", size)
		if got := truncateEventMessage(input); got != input {
			t.Fatalf("truncateEventMessage(%d runes) changed input", size)
		}
	}
	input := strings.Repeat("界", maxTextEventMessageRunes+1)
	want := strings.Repeat("界", maxTextEventMessageRunes) + truncationMarker
	if got := truncateEventMessage(input); got != want {
		t.Fatalf("truncateEventMessage(401 runes) = %q, want %q", got, want)
	}
}

func FuzzTruncateEventMessage(f *testing.F) {
	f.Add("")
	f.Add(strings.Repeat("x", maxTextEventMessageRunes))
	f.Add(strings.Repeat("界", maxTextEventMessageRunes+1))
	f.Add(string([]byte{0xff, 0xfe, 'x'}))

	f.Fuzz(func(t *testing.T, input string) {
		output := truncateEventMessage(input)
		if !utf8.ValidString(output) {
			t.Fatal("truncateEventMessage() returned invalid UTF-8")
		}
		if utf8.ValidString(input) && utf8.RuneCountInString(input) <= maxTextEventMessageRunes && output != input {
			t.Fatalf("short input changed: got %q", output)
		}
	})
}

func BenchmarkRenderText(b *testing.B) {
	diagnosis := validDiagnosis()
	for b.Loop() {
		if _, err := RenderText(diagnosis); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderJSON(b *testing.B) {
	diagnosis := validDiagnosis()
	for b.Loop() {
		if _, err := RenderJSON(diagnosis); err != nil {
			b.Fatal(err)
		}
	}
}
